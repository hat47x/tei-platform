package main

// Independent acceptance tests for B1, B5 (and B4) through the real tei binary.
// Expected values come only from the handwritten expectations fixed before the repair. Synthetic data only.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func kiShopWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for path, body := range map[string]string{
		"tei.workspace.yaml": "workspace: ki_shop\nformatVersion: 1\nsources:\n  - semantic\n  - applications\n  - databases\n",
		"semantic/shop/item.tei": `namespace shop

data Item {
    candidate-key ItemKey {
        field shop.item.item_id
    }
    attribute itemId type std.identifier required
    attribute code type std.identifier required immutable
}

data Ticket {
    candidate-key TicketKey {
        field shop.ticket.ticket_id
    }
    attribute ticketId type std.identifier required
    attribute status type std.code required
}

capability shop.item.register {
    input item shop.item
    outcome created shop.item
    effect create shop.item
}

capability shop.item.save {
    input item shop.item
    outcome saved shop.item
    effect update shop.item
}

capability shop.ticket.open {
    input ticket shop.ticket
    outcome opened shop.ticket
    effect create shop.ticket
}

capability shop.ticket.close {
    input ticket shop.ticket
    outcome closed shop.ticket
    effect update shop.ticket
}
`,
		"databases/core/database.tei": "database core {\n    kind relational\n    ownership managed-here\n    uses semantic shop\n}\n",
		"databases/core/contracts/item.tei": "contract core.item v1.0 {\n    read shop.item\n    write shop.item.code\n}\n",
		"databases/core/contracts/ticket.tei": "contract core.ticket v1.0 {\n    read shop.ticket\n    write shop.ticket.status\n}\n",
		"databases/core/persistence/item.tei": `persist core.item {
    database core
    semantic shop.item
    table public.items

    column shop.item.item_id -> item_id storage int64 required
    column shop.item.code -> code storage varchar required

    primary-key shop.item.item_id
}
`,
		"databases/core/persistence/ticket.tei": `persist core.ticket {
    database core
    semantic shop.ticket
    table public.tickets

    column shop.ticket.ticket_id -> ticket_id storage int64 required
    column shop.ticket.status -> status storage varchar required

    primary-key shop.ticket.ticket_id
}
`,
		"applications/shop/application.tei": `application shop {
    uses semantic shop

    database shop {
        target core
        access read-write
        requires {
            contract core.item ^1
            contract core.ticket ^1
        }
    }
}
`,
		"applications/shop/patterns/ticket-record.tei": `pattern shop.ticket_record record {
    data shop.ticket
    interaction {
        item shop.ticket.ticket_id
        command shop.ticket.close {
            input ticket shop.ticket.ticket_id
        }
    }
}
`,
		"applications/shop/patterns/close-ticket.tei": `pattern shop.close_ticket command {
    capability shop.ticket.close
    transition shop.ticket.status from "open" -> "closed"
    interaction {
        command shop.ticket.close {
            input ticket shop.ticket.ticket_id
        }
    }
}
`,
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

type kiSession struct {
	Filled    map[string]string `json:"filled"`
	Remaining []string          `json:"remaining"`
	Inputs    map[string]string `json:"inputs"`
	Complete  *bool             `json:"complete"`
	Next      *struct {
		Kind string `json:"kind"`
		Slot string `json:"slot"`
	} `json:"next"`
}

// complete is the conversation's completion as the binary reports it.
func (s kiSession) complete() bool {
	done := len(s.Remaining) == 0 && s.Inputs != nil && s.Next != nil && s.Next.Kind == "confirm"
	if s.Complete != nil {
		return done && *s.Complete
	}
	return done
}

func kiRunCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(sharedCLIBinary(t), args...)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	t.Logf("tei %s\n  err=%v\n  stdout=%s\n  stderr=%s", strings.Join(args, " "), err, strings.Join(strings.Fields(stdout.String()), " "), strings.TrimSpace(stderr.String()))
	return stdout.String() + stderr.String(), err
}

func kiDialogue(t *testing.T, root, operation string, answers ...string) (kiSession, string, error) {
	t.Helper()
	args := []string{"operation-dialogue-session", "-workspace", root, "-application", "shop", "-operation", operation, "-dialogue-channel", "natural-language"}
	for _, a := range answers {
		args = append(args, "-dialogue-answer", a)
	}
	out, err := kiRunCLI(t, args...)
	var s kiSession
	if err == nil {
		if jerr := json.Unmarshal([]byte(out), &s); jerr != nil {
			t.Fatalf("fixture: not JSON: %v\n%s", jerr, out)
		}
	}
	return s, out, err
}

const kiCreate = "shop.create.shop.item"

func TestKiB1BinaryCreateAsksImmutableAtStart(t *testing.T) {
	s, out, err := kiDialogue(t, kiShopWorkspace(t), kiCreate)
	if err != nil {
		t.Fatalf("fixture: %v %s", err, out)
	}
	if !strings.Contains(" "+strings.Join(s.Remaining, " ")+" ", " code ") {
		t.Errorf("B1: create does not ask code; remaining=%v", s.Remaining)
	}
}

func TestKiB1BinaryCreateIncompleteWithoutImmutable(t *testing.T) {
	s, out, err := kiDialogue(t, kiShopWorkspace(t), kiCreate, "item_id=1")
	if err != nil {
		t.Fatalf("fixture: %v %s", err, out)
	}
	if s.complete() || s.Inputs != nil || len(s.Remaining) != 1 || s.Remaining[0] != "code" {
		t.Errorf("B1: code unanswered, want complete=false remaining=[code]; got complete=%v remaining=%v inputs=%v", s.complete(), s.Remaining, s.Inputs)
	}
}

func TestKiB1BinaryControlUpdateDoesNotAskImmutable(t *testing.T) {
	s, out, err := kiDialogue(t, kiShopWorkspace(t), "shop.update.shop.item")
	if err != nil {
		t.Fatalf("fixture: %v %s", err, out)
	}
	if len(s.Remaining) != 1 || s.Remaining[0] != "item_id" {
		t.Errorf("B1 control: update remaining=%v, want only item_id", s.Remaining)
	}
}

func TestKiB5BinaryTwoAnswersComplete(t *testing.T) {
	s, out, err := kiDialogue(t, kiShopWorkspace(t), kiCreate, "item_id=1", "code=C-1")
	if err != nil {
		t.Fatalf("B5: two -dialogue-answer refused: %v\n%s", err, out)
	}
	if !s.complete() || s.Inputs["item_id"] != "1" || s.Inputs["code"] != "C-1" {
		t.Errorf("B5: want complete=true with both inputs; got complete=%v remaining=%v inputs=%v", s.complete(), s.Remaining, s.Inputs)
	}
}

// B5 independent of B1: a create of Ticket has two ordinary slots.
func TestKiB5BinaryTwoAnswersCompleteWithoutImmutable(t *testing.T) {
	root := kiShopWorkspace(t)
	s, out, err := kiDialogue(t, root, "shop.create.shop.ticket", "ticket_id=1", "status=open")
	if err != nil {
		t.Fatalf("B5: two -dialogue-answer refused: %v\n%s", err, out)
	}
	if !s.complete() || s.Inputs["ticket_id"] != "1" || s.Inputs["status"] != "open" {
		t.Errorf("B5: want complete=true; got complete=%v remaining=%v inputs=%v", s.complete(), s.Remaining, s.Inputs)
	}
}

func TestKiB5BinaryDuplicateAnswerRefused(t *testing.T) {
	_, out, err := kiDialogue(t, kiShopWorkspace(t), "shop.create.shop.ticket", "ticket_id=1", "ticket_id=2")
	if err == nil {
		t.Fatalf("a duplicate answer was accepted: %s", out)
	}
	if !strings.Contains(out, "ticket_id is given more than once") {
		t.Errorf("B5: refusal is not the existing per-slot rule: %s", out)
	}
}

func TestKiB5BinaryControlSingleAnswer(t *testing.T) {
	s, out, err := kiDialogue(t, kiShopWorkspace(t), "shop.create.shop.ticket", "ticket_id=1")
	if err != nil {
		t.Fatalf("control: %v %s", err, out)
	}
	if s.complete() || s.Filled["ticket_id"] != "1" || len(s.Remaining) != 1 || s.Remaining[0] != "status" {
		t.Errorf("control: got filled=%v remaining=%v", s.Filled, s.Remaining)
	}
}

func TestKiB5BinaryControlOtherFlagStillSingle(t *testing.T) {
	out, err := kiRunCLI(t, "operation-dialogue-session", "-workspace", kiShopWorkspace(t), "-application", "shop",
		"-operation", kiCreate, "-operation", kiCreate, "-dialogue-channel", "natural-language")
	if err == nil || !strings.Contains(out, "more than once") {
		t.Errorf("control: a repeated -operation was not refused: %v %s", err, out)
	}
}

func kiCLIChannel(t *testing.T, root, operation string) (support, name string) {
	t.Helper()
	out, err := kiRunCLI(t, "operation-dialogue", "-workspace", root, "-application", "shop", "-operation", operation, "-dialogue-format", "json")
	if err != nil {
		t.Fatalf("fixture: %v %s", err, out)
	}
	var channel struct {
		Binding     string `json:"binding"`
		Projections []struct{ Channel, Name, Support string }
	}
	if err := json.Unmarshal([]byte(out), &channel); err != nil {
		t.Fatalf("fixture: %v %s", err, out)
	}
	for _, p := range channel.Projections {
		if p.Channel == "cli" {
			return p.Support, p.Name
		}
	}
	t.Fatalf("fixture: no cli projection: %s", out)
	return "", ""
}

func TestKiB4BinaryOrdinaryUpdateSharingTransitionCapability(t *testing.T) {
	support, name := kiCLIChannel(t, kiShopWorkspace(t), "shop.update.shop.ticket")
	if support != "unsupported" {
		t.Errorf("B4: cli support=%q name=%q, want unsupported", support, name)
	}
}

func TestKiB4BinaryControlUnrelatedCapability(t *testing.T) {
	root := kiShopWorkspace(t)
	if err := os.WriteFile(filepath.Join(root, "applications/shop/patterns/item-record.tei"), []byte(`pattern shop.item_record record {
    data shop.item
    interaction {
        item shop.item.item_id
        command shop.item.save {
            input item shop.item.item_id
        }
    }
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	support, name := kiCLIChannel(t, root, "shop.update.shop.item")
	if support != "derived" || !strings.Contains(name, "shop.item.save") {
		t.Errorf("B4 control: cli support=%q name=%q, want derived", support, name)
	}
}
