//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"

	"tei/internal/applicationview"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/driver"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/referenceread"
	webcomposition "tei/reference/web-composition/go-host"
)

// referenceReads answers the row a reference item of a create page selects
// (#1127). It only reads: the values are proposals, and saving stays the one POST.
type referenceReads struct {
	application, environment core.CanonicalID
	// allowed is the check the save passes: the same providers and Action.
	allowed func(context.Context, webcomposition.Principal) (bool, error)
	read    func(pattern core.CanonicalID, key map[string]string) (referenceread.Result, error)
}

func declaredReferenceReads(
	world ir.World, appID, envID core.CanonicalID, policy webcomposition.Policy,
	authorize func(context.Context, webcomposition.Principal, string) (bool, error), dsn string,
) referenceReads {
	return referenceReads{
		application: appID, environment: envID,
		allowed: func(ctx context.Context, principal webcomposition.Principal) (bool, error) {
			if issuer, ok := policy.Providers[principal.ProviderID]; !ok || issuer != principal.Issuer {
				return false, nil
			}
			return authorize(ctx, principal, policy.ActionID)
		},
		read: func(pattern core.CanonicalID, key map[string]string) (referenceread.Result, error) {
			return referenceread.Rows(world, appID, pattern, envID, key, func() (*sql.DB, error) { return sql.Open("pgx", dsn) })
		},
	}
}

// pageLookup is one reference Pattern the page may read, and the page's inputs
// that are its complete key.
type pageLookup struct {
	Pattern core.CanonicalID `json:"pattern"`
	Keys    []string         `json:"keys"`
}

// pageLookup refuses at startup a reference the page could never read.
func (reads referenceReads) pageLookup(world ir.World, view applicationview.View, data, pattern core.CanonicalID) (pageLookup, error) {
	if reads.environment == "" {
		return pageLookup{}, errors.New("the declared update config needs referenceEnvironment")
	}
	if !slices.ContainsFunc(world.Environments, func(e environment.Environment) bool { return e.ID == reads.environment }) {
		return pageLookup{}, errors.New(referenceread.NoEnvironmentMessage(world, reads.environment))
	}
	keys := referenceread.RelationSourceKeys(world)
	for _, app := range world.Applications {
		for _, declared := range app.Patterns {
			if app.ID != reads.application || declared.ID != pattern {
				continue
			}
			names := keys[declared.Relation]
			for _, name := range names {
				if !slices.ContainsFunc(view.Items, func(i applicationview.Item) bool { return string(i.Attribute) == name }) {
					return pageLookup{}, fmt.Errorf("the key attribute %s of %s is not an item of the page", name, pattern)
				}
			}
			if len(names) != 0 {
				if err := reads.bound(world, data, pattern); err != nil {
					return pageLookup{}, err
				}
				return pageLookup{Pattern: pattern, Keys: names}, nil
			}
		}
	}
	return pageLookup{}, fmt.Errorf("the reference Pattern %s has no key", pattern)
}

// bound refuses a reference this Environment cannot read over the create's own
// database, which is the only connection the Host has for it.
func (reads referenceReads) bound(world ir.World, data, pattern core.CanonicalID) error {
	query, err := driver.NewResolver(world).ResolveReferenceContractQuery(reads.application, pattern)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(world.Persistence, func(m persistence.Mapping) bool {
		return m.SemanticData == data && m.Database == query.Database.ID
	}) {
		return fmt.Errorf("the reference Pattern %s reads another database than the create writes", pattern)
	}
	_, err = referenceread.Instance(world, reads.application, reads.environment, query.Datasource, query.Database.ID)
	return err
}

type lookupFill struct {
	Item    core.CanonicalID `json:"item"`
	Propose bool             `json:"propose"`
	Value   string           `json:"value"`
	Checked bool             `json:"checked"`
	Note    string           `json:"note"`
}

type lookupAnswer struct {
	State string       `json:"state"` // "row", "no-row" or "not-loaded"
	Items []lookupFill `json:"items"`
}

// serve reads only a lookup this page declares, by exactly its key, and answers
// only the declared outputs, never the rest of the row.
func (reads referenceReads) serve(w http.ResponseWriter, r *http.Request, principal webcomposition.Principal, world ir.World, view applicationview.View, lookups []pageLookup) {
	w.Header().Set("Cache-Control", "no-store")
	allowed, err := reads.allowed(r.Context(), principal)
	if err != nil {
		http.Error(w, "authorization unavailable", http.StatusServiceUnavailable)
		return
	}
	if !allowed {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		http.Error(w, "the query cannot be read", http.StatusBadRequest)
		return
	}
	i := slices.IndexFunc(lookups, func(l pageLookup) bool { return string(l.Pattern) == query.Get("lookup") })
	if i < 0 || len(query["lookup"]) != 1 || len(query) != len(lookups[i].Keys)+1 {
		http.Error(w, "unknown lookup", http.StatusBadRequest)
		return
	}
	key := map[string]string{}
	for _, name := range lookups[i].Keys {
		if len(query[name]) != 1 || query.Get(name) == "" {
			http.Error(w, "the lookup needs its complete key", http.StatusBadRequest)
			return
		}
		key[name] = query.Get(name)
	}
	answer := lookupAnswer{State: "not-loaded", Items: []lookupFill{}}
	_, outputs := referenceread.LookupOutputs(world, reads.application, view.Pattern)
	read, err := reads.read(lookups[i].Pattern, key)
	// A broken cardinality promise, including no row where one is declared, is a
	// failed read, as it is in tei view.
	switch {
	case err == nil:
		proposal, proposeErr := referenceread.Propose(read, view.Pattern, outputs[lookups[i].Pattern])
		if proposeErr != nil {
			log.Printf("reference lookup of the entry page: %v", proposeErr)
			break
		}
		if answer.State = "row"; proposal.RowCount == 0 {
			answer.State = "no-row"
		}
		for _, proposed := range proposal.Items {
			fill := lookupFill{Item: proposed.Item}
			switch proposed.State {
			case referenceread.LookupNoValue:
				fill.Note = "提案なし: 値がありません"
			case referenceread.LookupNotReturned:
				fill.Note = "提案なし: 問合せが返していません"
			default:
				j := slices.IndexFunc(view.Items, func(i applicationview.Item) bool { return i.Attribute == proposed.Item })
				if j < 0 {
					continue
				}
				shown := applicationview.FillOf(view.Items[j], proposed.Value, string(proposed.SourceAttribute))
				// A single-line input would drop a line break and save another value.
				fill.Propose = shown.Note == "提案: "+string(proposed.SourceAttribute) && !shown.Multiline
				fill.Value, fill.Checked, fill.Note = shown.Value, shown.Checked, shown.Note
			}
			answer.Items = append(answer.Items, fill)
		}
	default:
		// The error can carry connection detail, so it is not sent to the page.
		log.Printf("reference lookup of the entry page: %v", err)
	}
	if answer.State != "row" {
		for _, output := range outputs[lookups[i].Pattern] {
			note := "提案なし: 行がありません"
			if answer.State == "not-loaded" {
				note = "未取得"
			}
			answer.Items = append(answer.Items, lookupFill{Item: output.Item, Note: note})
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(answer)
}

// An item a person touched keeps what they left there, emptied included. An
// untouched one takes the new proposal or goes back to its initial value, and
// only the answer to the last question is used.
const declaredLookupScript = `
const touched = new Set();
form.addEventListener("input", event => {
  touched.add(event.target.name);
  // The note says where a proposal came from, not where a typed value did.
  event.target.parentNode.querySelector("span.lookup[data-for='" + event.target.name + "']")?.remove();
});
function fillLookup(lookup, keys, read, missing) {
  const items = new Map((read ? read.items : []).map(item => [item.item, item]));
  for (const target of form.elements) {
    if (!target.name || keys.includes(target) || touched.has(target.name)) continue;
    const item = items.get(target.name);
    if (!item && target.dataset.lookup !== lookup.pattern) continue;
    target.dataset.lookup = lookup.pattern;
    let note = target.parentNode.querySelector("span.lookup[data-for='" + target.name + "']");
    if (!note) {
      note = document.createElement("span");
      note.className = "lookup";
      note.dataset.for = target.name;
      target.after(note);
    }
    note.textContent = item ? item.note : missing;
    if (target.type === "checkbox") target.checked = item && item.propose ? item.checked : target.defaultChecked;
    else if (target.tagName === "SELECT") {
      target.value = item && item.propose ? item.value : "";
      if (!item || !item.propose) for (const option of target.options) if (option.defaultSelected) target.value = option.value;
    } else target.value = item && item.propose ? item.value : target.defaultValue;
  }
}
for (const lookup of lookups || []) {
  let asked = 0, waiting = false, edited = false;
  const keys = lookup.keys.map(name => form.elements.namedItem(name));
  // As the save sends it: a checkbox's .value is "on" whether it is checked or not.
  const valueOf = k => k.type === "checkbox" ? String(k.checked) : k.value;
  const hold = () => { if (!waiting) { waiting = true; lookupsPending++; } };
  const release = () => { if (waiting) { waiting = false; lookupsPending--; } };
  const ask = async () => {
    edited = false;
    const mine = ++asked;
    const query = new URLSearchParams({lookup: lookup.pattern});
    for (const k of keys) query.set(k.name, valueOf(k));
    // The previous key's proposals must not be sent with this key.
    const complete = keys.every(k => valueOf(k) !== "");
    fillLookup(lookup, keys, null, complete ? "照会中" : "未取得");
    // A superseded question no longer holds the save back.
    if (!complete) return release();
    hold();
    let read = null;
    try {
      const response = await fetch(location.pathname + "?" + query, {credentials: "same-origin"});
      if (response.ok) read = await response.json();
    } catch (error) {}
    if (mine !== asked) return;
    release();
    fillLookup(lookup, keys, read, "未取得");
  };
  for (const key of keys) {
    key.readOnly = false;
    // A key being typed is no longer the one asked about: drop that answer and
    // hold the save until the new key is committed and read.
    key.addEventListener("input", () => {
      edited = true;
      asked++;
      hold();
      fillLookup(lookup, keys, null, "未取得");
    });
    key.addEventListener("change", ask);
    // Typing back the previous value raises no change.
    key.addEventListener("blur", () => { if (edited) ask(); });
  }
}
`
