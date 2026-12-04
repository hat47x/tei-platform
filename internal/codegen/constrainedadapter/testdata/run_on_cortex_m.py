#!/usr/bin/env python3
"""Run cross-compiled TEI rules on an emulated Cortex-M and print the answers.

Why this exists: the generated C is already checked twice. A host build runs it
against the hand-written cases, and a Cortex-M0+ cross-build is inspected as an
object. Neither runs the *target* instruction stream. This script links the
cross-compiled object with a small driver and executes it on an emulated ARM
core, so the bytes the target compiler produced are the bytes that decide.

The driver writes its answers into a fixed RAM buffer and then sets a magic word.
The script polls that word and stops the core. No semihosting, no libc: the
emulated program needs nothing from the host but the two vector words the core
reads itself.

Unicorn is not a Go dependency and is not installed by this repository. When it
is missing the script exits 77 and the caller skips, the same way the C and ARM
compiler probes skip.

What this proves: the target instruction stream computes the authored answers on
an ARM core with no C library linked.
What it does not prove: timing, power, interrupts, or that a board boots this
image. There is no startup code beyond the stack word and the reset handler, and
no RTOS.
"""

import argparse
import json
import subprocess
import sys
from pathlib import Path

FLASH_BASE = 0x00000000
RAM_BASE = 0x20000000
RAM_SIZE = 0x20000
FLASH_SIZE = 0x40000
MAGIC = 0x54454931
SKIP = 77


def tool(toolchain: str, name: str) -> str:
    for candidate in (Path(toolchain) / name, Path(toolchain) / (name + ".exe")):
        if candidate.exists():
            return str(candidate)
    raise SystemExit(f"{name} not found in {toolchain}")


def build_driver(source: Path, work: Path, toolchain: str, cpu: str) -> Path:
    obj = work / "driver.o"
    command = [tool(toolchain, "arm-none-eabi-gcc"), "-std=c99", "-Os", f"-mcpu={cpu}",
               "-mthumb", "-ffreestanding", "-Wall", "-Wextra", "-Werror", "-c",
               str(source), "-o", str(obj)]
    result = subprocess.run(command, capture_output=True, text=True)
    if result.returncode != 0:
        raise SystemExit(f"driver compile failed:\n{result.stderr}")
    return obj


def link(work: Path, objects: list[Path], linker: Path, toolchain: str) -> Path:
    elf = work / "image.elf"
    command = [tool(toolchain, "arm-none-eabi-ld"), "-T", str(linker), "-o", str(elf)] + \
              [str(item) for item in objects]
    result = subprocess.run(command, capture_output=True, text=True)
    if result.returncode != 0:
        raise SystemExit(f"link failed:\n{result.stderr}")
    return elf


def emit_binary(elf: Path, work: Path, toolchain: str) -> bytes:
    binary = work / "image.bin"
    command = [tool(toolchain, "arm-none-eabi-objcopy"), "-O", "binary", str(elf), str(binary)]
    result = subprocess.run(command, capture_output=True, text=True)
    if result.returncode != 0:
        raise SystemExit(f"objcopy failed:\n{result.stderr}")
    return binary.read_bytes()


def symbol(elf: Path, name: str, toolchain: str) -> int:
    result = subprocess.run([tool(toolchain, "arm-none-eabi-nm"), str(elf)],
                            capture_output=True, text=True)
    if result.returncode != 0:
        raise SystemExit(f"nm failed:\n{result.stderr}")
    for line in result.stdout.splitlines():
        parts = line.split()
        if len(parts) == 3 and parts[2] == name:
            return int(parts[0], 16)
    raise SystemExit(f"symbol {name} not found in {elf}")


def run(image: bytes, results_address: int, magic_address: int, magic: int, slot_count: int,
        slot_size: int) -> list[dict]:
    from unicorn import Uc, UC_ARCH_ARM, UC_MODE_THUMB, UC_MODE_MCLASS, UcError
    from unicorn.arm_const import UC_ARM_REG_SP, UC_ARM_REG_PC

    machine = Uc(UC_ARCH_ARM, UC_MODE_THUMB | UC_MODE_MCLASS)
    machine.mem_map(FLASH_BASE, FLASH_SIZE)
    machine.mem_map(RAM_BASE, RAM_SIZE)
    machine.mem_write(FLASH_BASE, image)

    stack_top = int.from_bytes(image[0:4], "little")
    reset = int.from_bytes(image[4:8], "little")
    if stack_top < RAM_BASE or stack_top > RAM_BASE + RAM_SIZE:
        raise SystemExit(f"the vector table names a stack pointer outside RAM: {stack_top:#x}")
    machine.reg_write(UC_ARM_REG_SP, stack_top)
    machine.reg_write(UC_ARM_REG_PC, reset)

    # The driver ends in an idle loop, so the magic word is written once and
    # then never changes. A per-instruction poll costs a Python callback per
    # step, which turned a few thousand instructions into a two-minute run.
    #
    # The stop happens in the memory-write hook that sees the magic value, not
    # in a block hook: stopping from a block hook before the write is visible
    # leaves the word unset, and the run then looks like a driver that never
    # finished. The block hook only raises a count so a runaway loop is
    # reported as such instead of looking like a missing answer.
    blocks = {"count": 0}

    def on_memory_write(machine, access, address, size, value, user_data):
        if address == magic_address and value == magic:
            machine.emu_stop()
            return True
        return True

    def on_block(machine, address, size, user_data):
        blocks["count"] += 1
        return True

    machine.hook_add(8, on_block)            # UC_HOOK_BLOCK
    machine.hook_add(2048, on_memory_write)  # UC_HOOK_MEM_WRITE
    try:
        machine.emu_start(reset, 0, count=20_000_000)
    except UcError as error:
        raise SystemExit(f"emulation stopped: {error}")
    if int.from_bytes(machine.mem_read(magic_address, 4), "little") != magic:
        raise SystemExit(
            f"the driver did not finish after {blocks['count']} blocks: the magic word was not written")

    raw = machine.mem_read(results_address, slot_size * slot_count)
    slots = []
    for index in range(slot_count):
        start = index * slot_size
        read_count = int.from_bytes(raw[start + 12:start + 16], "little")
        slots.append({
            "result": int.from_bytes(raw[start:start + 4], "little"),
            "reason": int.from_bytes(raw[start + 4:start + 8], "little"),
            "status": int.from_bytes(raw[start + 8:start + 12], "little"),
            "readCount": read_count,
            "reads": [int.from_bytes(raw[start + 16 + 4 * i:start + 20 + 4 * i], "little")
                      for i in range(min(read_count, 4))],
        })
    return slots


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--toolchain", required=True)
    parser.add_argument("--object", required=True, help="cross-compiled rules object")
    parser.add_argument("--adapter", default="", help="cross-compiled adapter object, when the bundle has one")
    parser.add_argument("--driver", required=True)
    parser.add_argument("--linker", required=True)
    parser.add_argument("--work", required=True)
    parser.add_argument("--cpu", default="cortex-m0plus")
    parser.add_argument("--slots", type=int, default=24)
    parser.add_argument("--slot-size", type=int, default=32)
    # The magic word belongs to the driver, not to this script. Two drivers in
    # the same repository once used different words and the run looked like a
    # driver that never finished. Passing it in makes the pair explicit.
    parser.add_argument("--magic", type=lambda text: int(text, 0), default=MAGIC,
                        help="the value the driver writes when it has finished")
    args = parser.parse_args()

    try:
        import unicorn  # noqa: F401
    except ImportError:
        print("unicorn is not installed; skipping the emulated run", file=sys.stderr)
        return SKIP

    work = Path(args.work)
    work.mkdir(parents=True, exist_ok=True)
    driver = build_driver(Path(args.driver), work, args.toolchain, args.cpu)
    objects = [Path(args.object)]
    if args.adapter:
        objects.append(Path(args.adapter))
    objects.append(driver)
    elf = link(work, objects, Path(args.linker), args.toolchain)
    image = emit_binary(elf, work, args.toolchain)
    results_address = symbol(elf, "tei_results", args.toolchain)
    magic_address = symbol(elf, "tei_magic", args.toolchain)
    slots = run(image, results_address, magic_address, args.magic, args.slots, args.slot_size)
    print(json.dumps(slots))
    return 0


if __name__ == "__main__":
    sys.exit(main())


