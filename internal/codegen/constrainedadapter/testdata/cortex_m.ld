/* The linker script for an emulated Cortex-M: code and constants at address
 * zero, writable data in RAM. It is not a board's script: no bootloader, no
 * memory-mapped IO, no RTOS. The two words at the start of the image are the
 * vector table the core reads itself. */

ENTRY(tei_driver_entry)

MEMORY
{
    FLASH (rx)  : ORIGIN = 0x00000000, LENGTH = 256K
    RAM   (rwx) : ORIGIN = 0x20000000, LENGTH = 128K
}

SECTIONS
{
    .text :
    {
        KEEP(*(.vectors))
        *(.text*)
        *(.rodata*)
    } > FLASH

    .data :
    {
        *(.data*)
    } > RAM AT > FLASH

    .bss :
    {
        *(.bss*)
        *(COMMON)
    } > RAM

    tei_emulator_stack_top = ORIGIN(RAM) + LENGTH(RAM) - 8;
}
