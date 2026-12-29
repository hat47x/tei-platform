//go:build !tei_order_only && !tei_repair_only

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"tei/internal/applicationview"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/semantic"
	webcomposition "tei/reference/web-composition/go-host"
)

// withDeclaredCreatePage answers GET on the create's own route with its entry
// page, whose button posts the shown values back to host. The page is drawn once,
// so a page that could never be saved stops the start.
func withDeclaredCreatePage(
	host http.Handler, world ir.World, create operations.DeclaredCreate,
	verifySession func(*http.Request) (webcomposition.Principal, error), csrf webcomposition.CSRFConfig,
) (http.Handler, error) {
	view, err := applicationview.Build(world, create.Application, create.Pattern)
	if err != nil {
		return nil, err
	}
	// Another command of the same pattern has nothing behind its button here.
	view.Commands = slices.DeleteFunc(view.Commands, func(c applicationview.Command) bool { return c.Capability != create.Capability })
	taken := map[core.CanonicalID]bool{}
	for _, command := range view.Commands {
		for _, input := range command.Inputs {
			taken[input.Attribute] = true
		}
	}
	for _, attribute := range create.MustFill {
		// A NOT NULL column is filled or refused by the database; a nullable one would keep NULL without a word.
		if !taken[attribute] {
			return nil, fmt.Errorf("the create %s does not take the required or key attribute %s, and its column may be NULL: take it as an input, or declare the column required", create.Operation, attribute)
		}
	}
	fills := map[core.CanonicalID]applicationview.Fill{}
	keyItems := [][2]string{} // the key inputs, to say which row to look for
	for i, item := range view.Items {
		if zone := applicationview.MomentZone(world, create.Application, item.Type); zone != "" {
			// shortcut: this control cannot tell the two passes of a repeated hour apart, so such a time is refused; offer an offset when a declared zone needs it.
			view.Items[i].Input, view.Items[i].Label = "datetime-local", item.Label+"（"+zone+"）"
		}
		if item.Lookup != nil {
			// shortcut: the plain entry page cannot pick a referenced row; read the row as `tei view -environment` does when a create needs one.
			return nil, fmt.Errorf("the entry page of %s cannot fill its reference item %s yet", create.Operation, item.Attribute)
		}
		if !taken[item.Attribute] {
			return nil, fmt.Errorf("the entry page of %s shows %s, which the create does not take", create.Operation, item.Attribute)
		}
		delete(taken, item.Attribute)
		if slices.Contains(create.Keys, item.Attribute) {
			keyItems = append(keyItems, [2]string{string(item.Attribute), view.Items[i].Label})
		}
		if initial := semanticAttribute(world, item.Attribute).Value; initial != nil {
			fills[item.Attribute] = applicationview.InitialFill(view.Items[i], *initial)
		}
	}
	for attribute := range taken {
		return nil, fmt.Errorf("the entry page of %s has no item for the create's input %s", create.Operation, attribute)
	}
	page, err := applicationview.RenderEntryHTML(view, "新しい1件を入力します。", fills)
	if err != nil {
		return nil, err
	}
	head, tail, found := strings.Cut(page, "</body>")
	if !found {
		return nil, fmt.Errorf("the entry page of %s has no body", create.Operation)
	}
	issuer, err := webcomposition.NewCSRFIssuer(csrf)
	if err != nil {
		return nil, err
	}
	allKeys := slices.Clone(create.Keys)
	slices.Sort(allKeys)
	keys, err := json.Marshal(keyItems)
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			host.ServeHTTP(w, r)
			return
		}
		principal, err := verifySession(r)
		if err != nil {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		issued, err := issuer.Issue(principal)
		if err != nil {
			http.Error(w, "the entry page is unavailable", http.StatusServiceUnavailable)
			return
		}
		token, _ := json.Marshal(issued.Token)
		http.SetCookie(w, issued.Cookie)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = fmt.Fprintf(w, "%s<script>const csrfToken=%s,keyItems=%s,keyCount=%d;%s</script></body>%s", head, token, keys, len(slices.Compact(allKeys)), declaredCreateScript, tail)
	}), nil
}

func semanticAttribute(world ir.World, id core.CanonicalID) semantic.Attribute {
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			for _, attribute := range data.Attributes {
				if attribute.ID == id {
					return attribute
				}
			}
		}
	}
	return semantic.Attribute{}
}

// The script sends what the page shows. A native form submit would turn a line
// feed into CRLF and leave an unchecked box out. A date or number the browser
// cannot read has an empty value, which would be saved as NULL, so it stops here.
//
// The browser may repeat a POST on its own when a connection closes, so only a
// refusal decided from the request alone says that nothing was saved. A code that
// is not listed as answered before a write leaves the result unknown.
const declaredCreateScript = `
const form = document.querySelector("form"), button = form.querySelector("button[data-capability]");
const answer = document.createElement("p");
answer.id = "create-answer";
answer.setAttribute("role", "status");
form.append(answer);
const refusals = [
  "COMMAND_NOT_DECLARED", "COMMAND_UNAUTHORIZED", "COMMAND_BUSINESS_DENIED", "COMMAND_RESOURCE_CONFLICT",
  "COMMAND_EXECUTOR_UNAVAILABLE", "COMMAND_AUTHORIZER_UNAVAILABLE", "COMMAND_TRANSACTION_BEGIN_FAILED",
  "COMMAND_PERIOD_CLOSED", "COMMAND_PERIOD_SCOPE_UNKNOWN", "COMMAND_PERIOD_SCOPE_UNAVAILABLE",
  "COMMAND_PERIOD_STATE_UNAVAILABLE", "COMMAND_PERIOD_STATE_FAILED",
  "SAVE_EXPECTED_STATE_CONFLICT", "TARGET_PERMISSION_UNAVAILABLE", "ENVIRONMENT_PREREQUISITE_MISMATCH"
];
const show = (state, text) => { answer.dataset.state = state; answer.textContent = text; };
form.addEventListener("submit", event => event.preventDefault());
button.addEventListener("click", async () => {
  if (button.disabled) return;
  const body = {};
  for (const item of form.elements) {
    if (!item.name) continue;
    if (item.validity.badInput || item.validity.valueMissing) {
      show("not-saved", "保存していません。入力を確かめてください。");
      item.reportValidity();
      return;
    }
    body[item.name.split(".").pop()] = item.type === "checkbox" ? String(item.checked) : item.value;
  }
  button.disabled = true;
  // The values as sent: the boxes can be edited after the answer.
  const sent = keyItems.map(([name, label]) => [label, body[name.split(".").pop()]])
    .filter(([, value]) => value).map(([label, value]) => label + "＝" + value);
  // A key the database fills, or one left empty, is not here.
  const clue = sent.length ? "（送った値：" + sent.join("、") + "）同じ値の行があっても、今の送信が書いたとは限りません。" +
    (sent.length < keyCount ? "送っていないキーの項目があるため、この値だけでは行を特定できないことがあります。" : "") : "";
  show("sending", "送信中です。");
  let result = null;
  try {
    const response = await fetch(location.pathname, {
      method: "POST", credentials: "same-origin",
      headers: {"Content-Type": "application/json", "X-CSRF-Token": csrfToken}, body: JSON.stringify(body)
    });
    const read = await response.json();
    if (read && response.ok === (read.status === "applied")) result = read;
  } catch (error) {}
  const code = result && result.code || "";
  if (result && result.status === "applied") {
    show("saved", "保存しました。");
  } else if (result && result.status === "rejected" && ["INVALID_REQUEST", "KEY_INCOMPLETE", "INVALID_COMMAND_INPUT"].includes(code)) {
    show("not-saved", "保存していません。入力を直してください。" + (result.message || ""));
    button.disabled = false;
  } else if (result && result.status === "rejected" && refusals.includes(code)) {
    show("refused", "受け付けられませんでした（" + code + "）。同じ番号がすでにあるか、権限がない場合があります。送り直す前に、保存済みかどうかを確かめてください。" + clue);
  } else {
    show("unknown", "保存できたかどうかを確認できません。送り直さずに、保存済みかどうかを確かめてください。" + clue);
  }
});
`
