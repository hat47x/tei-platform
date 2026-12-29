package targetgen

import (
	"bytes"
	"fmt"
	"html"
	"strings"
)

// screenDetailLink is the optional link from a list row to another generated
// reader. Bindings are explicit: each detail input names the list-row
// Attribute whose value it takes. The display position is never a binding.
type screenDetailLink struct {
	Reader   *Reader
	Bindings map[string]string
}

// screenHTML is the page the generated application serves at GET /.
//
// It follows the same DOM contract the product's own browse page uses — the
// columns in the header, a row number cell, answer cells carrying `answer-<state>`,
// a `.coverage` statement — so one browser adapter can observe both screens
// and the claim "the same answers are visible" is structural rather than a
// comparison of two unrelated renderers.
const screenHTML = `<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Title}}</title>
<style>
body{margin:0;font-family:system-ui,sans-serif;line-height:1.5}
main{padding:1.5rem 2rem 3rem}
h1{font-size:1.4rem;margin:0 0 .5rem}
.meta{display:grid;grid-template-columns:repeat(auto-fit,minmax(14rem,1fr));gap:.25rem .9rem;color:#444;margin:.5rem 0}
.meta span{font-variant-numeric:tabular-nums}
.coverage{border-left:4px solid #b8860b;padding:.5rem .9rem;margin:1rem 0;background:rgba(184,134,11,.08)}
.search{display:flex;flex-wrap:wrap;align-items:end;gap:.5rem 1rem;margin:1rem 0}
.search label{display:flex;flex-direction:column;gap:.2rem;font-size:.85rem}
.search input{padding:.3rem .45rem}
.unsearched{color:#444;margin:1rem 0}
tr.selected{background:rgba(255,215,0,.18)}
.selected-row{border-left:4px solid #2e6da4;padding:.5rem .9rem;margin:1rem 0;background:rgba(46,109,164,.08)}
.selected-row dl{display:grid;grid-template-columns:max-content 1fr;gap:.15rem .7rem;margin:.3rem 0 0}
.selected-row dt{font-weight:600}
.selected-row dd{margin:0}
.selected-missing{color:#a93226;margin:.5rem 0}
.scroll{overflow-x:auto;-webkit-overflow-scrolling:touch}
table{width:100%;border-collapse:collapse;margin-top:.75rem}
th,td{border:1px solid #bbb;padding:.35rem .6rem;text-align:left;vertical-align:top;font-size:.9rem}
th{background:rgba(127,127,127,.12)}
.answer-satisfied{color:#186a3b;font-weight:600}
.answer-not-satisfied{color:#a93226;font-weight:600}
.answer-undecided{color:#7d6608;font-weight:600}
.empty{color:#666;font-style:italic}
@media (max-width:640px){
main{padding:1rem .75rem 3rem}
h1{font-size:1.2rem}
.meta{grid-template-columns:1fr;gap:.2rem}
th,td{padding:.3rem .45rem;font-size:.85rem}
}
</style>
</head>
<body>
<main>
<h1>{{.Title}}</h1>
<div class="meta">
{{range .Meta}}<span>{{.}}</span>
{{end}}</div>
{{if .Inputs}}<form class="search" method="get" action="/">
{{range .Inputs}}<label>{{.Name}} <input name="{{.Name}}" value="{{.Value}}"{{if .Required}} required{{end}}></label>{{end}}
{{if .SelectedToken}}<input type="hidden" name="selected" value="{{.SelectedToken}}">{{end}}
<button type="submit">Search</button>
</form>
{{end}}
{{if .Searched}}<div class="coverage"><strong>coverage: {{.Coverage}}</strong> — {{.CoverageWhy}}</div>
{{if .SelectedValues}}<div class="selected-row" data-screen-selected><strong>Selected row</strong><dl>
{{range .SelectedValues}}<dt>{{.Attribute}}</dt><dd>{{.Value}}</dd>{{end}}</dl></div>
{{end}}
{{if .SelectedMissing}}<p class="selected-missing">The selected key is not in this result.</p>{{end}}
{{if .OperationForms}}<section class="operations"><h2>Operations on the selected row</h2>
{{range .OperationForms}}<form class="operation" method="post" action="{{.Route}}" data-operation-id="{{.ID}}" data-target-key="{{$.SelectedToken}}" data-body="{{.Body}}" onsubmit="return screenOperationSubmit(event, this)">
<h3>{{.ID}}</h3>
{{range .Mutable}}<label>{{.Name}} <input name="{{.Name}}" value="{{.Value}}"></label>
{{end}}<button type="submit">Send operation</button>
<div class="operation-answer" role="status" aria-live="polite"></div></form>
{{end}}</section>{{end}}
{{if .Rows}}<div class="scroll" data-screen-rows>
<table>
<thead><tr>{{range .Keys}}<th class="key">{{.}}</th>{{end}}<th>row number</th>{{range .Columns}}<th>{{.}}</th>{{end}}{{range .Rules}}<th>{{.}}</th>{{end}}{{if .DetailColumn}}<th>detail</th>{{end}}</tr></thead>
<tbody>
{{range .Rows}}<tr{{if .Selected}} class="selected"{{end}}>{{range .Keys}}<td class="key">{{.}}</td>{{end}}<td>{{if .SelectHref}}<a href="{{.SelectHref}}">{{.Position}}</a>{{else}}{{.Position}}{{end}}</td>{{range .Values}}<td>{{.}}</td>{{end}}{{range .Answers}}<td class="answer-{{.State}}">{{.State}}</td>{{end}}{{if $.DetailColumn}}<td>{{if .DetailHref}}<a href="{{.DetailHref}}">Detail</a>{{end}}</td>{{end}}</tr>
{{end}}</tbody>
</table>
</div>
{{else}}<p class="empty">No rows.</p>
{{end}}
{{if .Reasons}}<div class="scroll">
<table class="reasons">
<thead><tr><th>row number</th><th>rule</th><th>reason</th></tr></thead>
<tbody>
{{range .Reasons}}<tr><td>{{.Position}}</td><td>{{.Rule}}</td><td class="reason">{{.Reason}}</td></tr>
{{end}}</tbody>
</table>
</div>
{{end}}
{{if .Relations}}<h2>Rules about the relation as a whole</h2>
<div class="scroll">
<table>
<thead><tr><th>rule</th><th>answer</th><th>reason</th></tr></thead>
<tbody>
{{range .Relations}}<tr><td>{{.Rule}}</td><td class="answer-{{.Answer}}">{{.Answer}}</td><td>{{.Reason}}</td></tr>
{{end}}</tbody>
</table>
</div>
{{end}}{{else}}<p class="unsearched">Not searched yet. Enter the conditions and search.</p>
{{end}}{{if .OperationForms}}<script>
// The generated operation route returns the existing operationAnswer shape
// (status, code, conflict, message). This display classification mirrors the
// existing DeclaredUpdateAnswerEvidence plus Classify: an unrecognised answer
// is never made successful, an unknown outcome never offers a resend, and a
// confirmed write whose separate re-read failed stays its own class.
// The message text is not used for classification and is not shown.
var screenOperationViews = {
  confirmed: {
    category: "confirmed", write: "applied-confirmed",
    display: "確定: 操作は確定しました。",
    nextAction: "表示を最新にする必要があるときだけ、一覧を読み直してください。操作を再送しないでください。",
    action: "none", resend: "never", resendAllowed: false,
    lookupRequired: false, lookupAvailable: false, lookupUnavailable: false,
    rereadRequired: false, rereadFailed: false
  },
  confirmedRereadFailed: {
    category: "confirmed-reread-failed", write: "applied-confirmed",
    display: "確定済み（再読失敗）: 操作は確定しましたが、一覧の再読に失敗し、表示の更新だけ確認できていません。",
    nextAction: "「一覧を読み直す」で読み取りだけをやり直してください。操作を再送しないでください。",
    action: "reread-list", resend: "never", resendAllowed: false,
    lookupRequired: false, lookupAvailable: false, lookupUnavailable: false,
    rereadRequired: true, rereadFailed: true
  },
  knownConflict: {
    category: "known-conflict", write: "not-applied-confirmed",
    display: "既知の競合: 書込みは行われていません（書込み無しが確認済み）。",
    nextAction: "対象キーを権限に従って再読し、現在の内容を確認してから、改めて明示的に操作してください。",
    action: "reread-target-then-new-operation", resend: "after-reread-and-new-operation", resendAllowed: false,
    lookupRequired: false, lookupAvailable: false, lookupUnavailable: false,
    rereadRequired: true, rereadFailed: false
  },
  knownRejection: {
    category: "known-rejection", write: "not-applied-confirmed",
    display: "拒否（未実行）: 操作は実行されていません（書込み無し）。",
    nextAction: "入力または権限を確認してください。",
    action: "check-input", resend: "never", resendAllowed: false,
    lookupRequired: false, lookupAvailable: false, lookupUnavailable: false,
    rereadRequired: false, rereadFailed: false
  },
  failedUnavailable: {
    category: "failed", write: "not-established",
    display: "失敗: 操作は完了しませんでした。確定したかどうかは確認できません。 照会不可: 操作IDまたは認可済み照会入口がありません。再送しないでください。",
    nextAction: "照会入口が使えないため結果を確認できません。同じ操作を再送しないでください。読み直して期待した値になっていても、この操作が書いた証拠にはなりません。",
    action: "lookup-unavailable", resend: "never", resendAllowed: false,
    lookupRequired: true, lookupAvailable: false, lookupUnavailable: true,
    rereadRequired: false, rereadFailed: false
  },
  unknownUnavailable: {
    category: "outcome-unknown", write: "unknown",
    display: "結果不明: 操作が確定したかどうかを確認できません（書込みの有無は未決です）。 照会不可: 操作IDまたは認可済み照会入口がありません。再送しないでください。",
    nextAction: "照会入口が使えないため結果を確認できません。同じ操作を再送しないでください。読み直して期待した値になっていても、この操作が書いた証拠にはなりません。",
    action: "lookup-unavailable", resend: "never", resendAllowed: false,
    lookupRequired: true, lookupAvailable: false, lookupUnavailable: true,
    rereadRequired: false, rereadFailed: false
  }
};

function screenOperationViewCopy(view) {
  var copy = {};
  for (var key in view) { copy[key] = view[key]; }
  return copy;
}

// Only a known and consistent answer is a confirmed fact. Anything else,
// including a code added later, stays outcome-unknown.
var screenOperationPreWriteCodes = [
  "METHOD_NOT_ALLOWED", "HOST_NOT_CONFIGURED", "HOST_REFUSED", "OPERATION_INTERNAL_ERROR",
  "INVALID_REQUEST", "KEY_INCOMPLETE", "NOTHING_TO_SET", "PRECONDITION_REQUIRED", "TRANSITION_TARGET_FIXED",
  "TRANSITION_UNRESOLVED", "TRANSITION_GUARD_UNRESOLVED", "TRANSITION_GUARD_NOT_SATISFIED",
  "TRANSITION_GUARD_UNDECIDED", "TRANSITION_GUARD_UNAVAILABLE", "TRANSITION_GUARD_EXPECTATION_CONFLICT",
  "TRANSITION_SOURCE_MISMATCH", "WORKSPACE_REVISION_REQUIRED", "TARGET_OUT_OF_SCOPE",
  "TARGET_PERMISSION_DENIED", "TARGET_PERMISSION_UNAVAILABLE",
  "COMMAND_NOT_DECLARED", "INVALID_COMMAND_INPUT", "COMMAND_EXECUTOR_UNAVAILABLE",
  "COMMAND_AUTHORIZER_UNAVAILABLE", "COMMAND_UNAUTHORIZED", "COMMAND_BUSINESS_DENIED", "COMMAND_TRANSACTION_BEGIN_FAILED",
  "ENVIRONMENT_PREREQUISITE_MISMATCH",
  "COMMAND_PERIOD_STATE_UNAVAILABLE", "COMMAND_PERIOD_SCOPE_UNKNOWN", "COMMAND_PERIOD_STATE_FAILED",
  "COMMAND_PERIOD_SCOPE_UNAVAILABLE", "COMMAND_PERIOD_CORRECTION_REQUIRED", "COMMAND_PERIOD_CLOSED",
  "COMMAND_DATASOURCE_READ_ONLY",
  "WRITER_MISMATCH"
];

// A browser may send one fetch twice: when a reused connection closes before
// the answer, it repeats the POST and the script sees only the second answer.
// The first may have written. Only a refusal decided from the request and the
// declaration alone would have refused the first one as well; any other one,
// including a code added later, does not establish that nothing was written.
var screenOperationRequestOnlyCodes = [
  "METHOD_NOT_ALLOWED", "INVALID_REQUEST", "KEY_INCOMPLETE", "NOTHING_TO_SET", "PRECONDITION_REQUIRED",
  "TRANSITION_TARGET_FIXED", "TRANSITION_SOURCE_MISMATCH", "WORKSPACE_REVISION_REQUIRED", "INVALID_COMMAND_INPUT"
];

function screenOperationClassify(answer, rereadFailed) {
  var status = answer ? answer.status : "";
  var code = answer && answer.code !== undefined ? answer.code : "";
  var conflict = answer && answer.conflict !== undefined ? answer.conflict : "";
  var view = screenOperationViews.unknownUnavailable;
  if (typeof status !== "string" || typeof code !== "string" || typeof conflict !== "string") {
    view = screenOperationViews.unknownUnavailable;
  } else if (status === "applied" && code === "" && conflict === "") {
    view = screenOperationViews.confirmed;
  } else if (status === "rejected") {
    if (code === "COMMAND_EXECUTION_FAILED" || code === "TIMEOUT" || code === "UNDECLARED_COMMAND_EFFECT") {
      view = screenOperationViews.failedUnavailable;
    } else if ((code === "SAVE_EXPECTED_STATE_CONFLICT" &&
          (conflict === "" || conflict === "row-version" || conflict === "expected-state" || conflict === "missing")) ||
        ((code === "COMMAND_RESOURCE_CONFLICT" || code === "SAVE_DETAIL_DIGEST_CONFLICT") && conflict === "")) {
      view = screenOperationViews.knownConflict;
    } else if ((code === "STALE_WORKSPACE_REVISION" && (conflict === "" || conflict === "workspace-revision")) ||
        (screenOperationPreWriteCodes.indexOf(code) !== -1 && conflict === "")) {
      view = screenOperationViews.knownRejection;
    }
  }
  view = screenOperationViewCopy(view);
  if (view.category === "known-conflict" ||
      (view.category === "known-rejection" && screenOperationRequestOnlyCodes.indexOf(code) === -1)) {
    view.write = "not-established";
    view.display = (view.category === "known-conflict" ? "既知の競合: " : "拒否: ") +
      "この応答の処理では書き込んでいません。ただし、通信の再送により、先に届いた同じ操作が書き込んだ可能性があります。";
    view.nextAction = (view.category === "known-rejection" ? "入力または権限を確認してください。" : "") +
      "対象を読み直して現在の内容を確認してください。必要な場合だけ、改めて明示的に操作してください。";
  }
  if (rereadFailed) {
    if (view.category === "confirmed") {
      view = screenOperationViewCopy(screenOperationViews.confirmedRereadFailed);
    } else {
      view.rereadFailed = true;
    }
  }
  return view;
}

var screenOperationState = {seq: 0, pending: {}, appliedSeq: {}, completed: {}};

// A BFF may add this non-secret marker to the generated page. Its authenticated
// same-origin token endpoint is read once when the page is loaded; the token
// itself is not placed in the HTML. A screen without the marker keeps the
// original request path (the tests that supply their own Host credentials use
// that path), while the Host still requires CSRF independently.
var screenOperationCSRF = {delivery: false, ready: null};
(function () {
  if (typeof document === "undefined") { return; }
  var meta = document.querySelector('meta[name="tei-csrf-delivery"]');
  if (!meta) { return; }
  var tokenPath = meta.getAttribute("content") || "";
  screenOperationCSRF.delivery = true;
  if (!tokenPath) {
    // A present but empty delivery marker is a configuration error, not a
    // request to fall back to sending without a CSRF proof.
    screenOperationCSRF.ready = Promise.resolve(null);
    return;
  }
  screenOperationCSRF.ready = fetch(tokenPath, {
    method: "GET",
    headers: {"Accept": "application/json"},
    credentials: "same-origin",
    cache: "no-store",
    redirect: "error"
  }).then(function(response) {
    if (!response.ok) { throw new Error("csrf token unavailable"); }
    return response.json();
  }).then(function(delivery) {
    if (!delivery || typeof delivery.token !== "string" || delivery.token === "" ||
        typeof delivery.header !== "string" || delivery.header === "") {
      throw new Error("csrf token unavailable");
    }
    return delivery;
  }).catch(function() {
    return null;
  });
})();

function screenOperationRender(form, id, view, stale) {
  var slot = form.querySelector(".operation-answer");
  if (!slot) { return; }
  slot.setAttribute("data-operation-id", id);
  slot.setAttribute("data-category", view.category);
  slot.setAttribute("data-write", view.write);
  slot.setAttribute("data-action", view.action);
  slot.setAttribute("data-resend", view.resend);
  slot.setAttribute("data-resend-allowed", String(view.resendAllowed));
  slot.setAttribute("data-lookup-unavailable", String(view.lookupUnavailable));
  slot.setAttribute("data-reread-failed", String(view.rereadFailed));
  slot.setAttribute("data-reread-applied", "false");
  slot.setAttribute("data-stale", stale ? "true" : "false");
  slot.textContent = "";
  var display = document.createElement("p");
  display.className = "operation-result-display";
  display.textContent = view.display;
  slot.appendChild(display);
  var next = document.createElement("p");
  next.className = "operation-result-next";
  next.textContent = view.nextAction;
  slot.appendChild(next);
  if (stale) {
    var old = document.createElement("p");
    old.className = "operation-result-stale";
    old.textContent = "この応答は、同じ対象のより新しい操作の応答より古いため、現在の表示には反映していません。";
    slot.appendChild(old);
  }
  var button = form.querySelector('button[type="submit"]');
  if (button && !view.resendAllowed) { button.disabled = true; }
}

// A successful applied answer is followed by a separate GET. When that GET
// returns the same generated screen, show its selected row and table rather
// than leaving the pre-operation values beside a confirmed result. The result
// slot stays in this document so the person can still read what was confirmed;
// the submitted form's material is replaced by the freshly read version for
// the next page load and remains unable to resend this completed operation.
// A newer operation for the same target makes this reread stale: it must not
// overwrite the newer state or turn the older confirmed result into a failure.
// If the fresh document lacks the parts this screen can identify, the display
// update is unconfirmed rather than guessed at a page shape.
function screenOperationRefreshFromReread(html, form, seq, target) {
  if (seq < (screenOperationState.appliedSeq[target] || 0)) { return "stale"; }
  for (var pendingID in screenOperationState.pending) {
    var pending = screenOperationState.pending[pendingID];
    if (pending && pending.target === target && pending.seq > seq) { return "stale"; }
  }
  var fresh;
  try { fresh = new DOMParser().parseFromString(html, "text/html"); } catch (error) { return "unavailable"; }
  if (!fresh) { return "unavailable"; }
  var currentRows = document.querySelector("[data-screen-rows]");
  var freshRows = fresh.querySelector("[data-screen-rows]") || fresh.querySelector("p.empty");
  var currentSelected = document.querySelector("[data-screen-selected]");
  // A saved row can leave the list's own condition. The fresh page then says
  // so instead of showing the row; that is a successful reread as well.
  var freshSelected = fresh.querySelector("[data-screen-selected]") || fresh.querySelector(".selected-missing");
  if (!currentRows || !freshRows || !currentSelected || !freshSelected) { return "unavailable"; }
  var freshForms = {};
  fresh.querySelectorAll("form.operation").forEach(function(item) {
    freshForms[item.getAttribute("data-operation-id")] = item;
  });
  // Only the screen for the same complete key can say what became of this row.
  var freshOwn = freshForms[form.getAttribute("data-operation-id")];
  if (fresh.querySelector("[data-screen-selected]")) {
    if (!freshOwn || freshOwn.getAttribute("data-target-key") !== target) { return "unavailable"; }
  } else {
    var freshKey = fresh.querySelector('form.search input[name="selected"]');
    if (!freshKey || freshKey.value !== target) { return "unavailable"; }
  }
  currentSelected.replaceWith(document.importNode(freshSelected, true));
  if (freshRows.hasAttribute("data-screen-rows")) {
    currentRows.innerHTML = freshRows.innerHTML;
  } else {
    currentRows.replaceChildren(document.importNode(freshRows, true));
  }
  // Every operation offered for this row carries the displayed version, so all
  // of them follow the new display. An input somebody has already changed
  // keeps its old material: the Host then refuses it instead of overwriting a
  // value that person has not seen. An operation the fresh page no longer
  // offers cannot be sent from here.
  document.querySelectorAll("form.operation").forEach(function(item) {
    var freshForm = freshForms[item.getAttribute("data-operation-id")];
    if (!freshForm) {
      item.querySelector('button[type="submit"]').disabled = true;
      return;
    }
    var inputs = Array.from(item.querySelectorAll("input[name]"));
    if (item !== form && inputs.some(function(input) { return input.value !== input.defaultValue; })) { return; }
    item.setAttribute("data-body", freshForm.getAttribute("data-body"));
    inputs.forEach(function(input) {
      freshForm.querySelectorAll("input[name]").forEach(function(freshInput) {
        if (freshInput.getAttribute("name") !== input.getAttribute("name")) { return; }
        input.defaultValue = freshInput.value;
        input.value = freshInput.value;
      });
    });
  });
  return "applied";
}

function screenOperationAccept(form, id, seq, target, answer, rereadFailed, afterReread) {
  if (!afterReread) {
    var pending = screenOperationState.pending[id];
    if (!pending || pending.seq !== seq) { return; }
    delete screenOperationState.pending[id];
  } else {
    var done = screenOperationState.completed[id];
    if (!done || done.seq !== seq) { return; }
  }
  var view = screenOperationClassify(answer, rereadFailed);
  var stale = seq < (screenOperationState.appliedSeq[target] || 0);
  if (!stale) { screenOperationState.appliedSeq[target] = seq; }
  screenOperationState.completed[id] = {seq: seq, target: target, view: view, answer: answer};
  screenOperationRender(form, id, view, stale);
  if (view.category === "confirmed" && !rereadFailed) {
    fetch(window.location.href, {method: "GET", cache: "no-store", credentials: "same-origin"})
      .then(function(response) {
        if (!response.ok) { throw new Error("reread answer was not 2xx"); }
        return response.text();
      })
      .then(function(html) {
        var refreshState = screenOperationRefreshFromReread(html, form, seq, target);
        if (refreshState === "stale") { return; }
        if (refreshState !== "applied") {
          screenOperationAccept(form, id, seq, target, answer, true, true);
          return;
        }
        var slot = form.querySelector(".operation-answer");
        if (slot) { slot.setAttribute("data-reread-applied", "true"); }
      })
      .catch(function() {
        screenOperationAccept(form, id, seq, target, answer, true, true);
      });
  }
}

function screenOperationAnswerFromText(text, httpOK) {
  var parsed;
  try { parsed = JSON.parse(text); } catch (error) { parsed = null; }
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) { parsed = null; }
  if (!parsed || (!httpOK && parsed.status === "applied") || (httpOK && parsed.status === "rejected")) {
    return {status: "unknown", code: "HOST_OUTCOME_UNKNOWN"};
  }
  return parsed;
}

// A token that could not be obtained before sending is not a write result.
// Release the pending reservation and make no POST; only a fresh page load can
// try to read the token again.
function screenOperationNotSent(form, id, seq) {
  var pending = screenOperationState.pending[id];
  if (!pending || pending.seq !== seq) { return; }
  delete screenOperationState.pending[id];
  var button = form.querySelector('button[type="submit"]');
  if (button) { button.disabled = false; }
  var slot = form.querySelector(".operation-answer");
  if (!slot) { return; }
  slot.setAttribute("data-operation-id", id);
  slot.setAttribute("data-category", "not-sent");
  slot.setAttribute("data-write", "not-written");
  slot.setAttribute("data-action", "none");
  slot.setAttribute("data-resend", "never");
  slot.setAttribute("data-resend-allowed", "false");
  slot.setAttribute("data-lookup-unavailable", "false");
  slot.setAttribute("data-reread-failed", "false");
  slot.setAttribute("data-stale", "false");
  slot.textContent = "認証情報を取得できませんでした。操作は送信していません。ページを読み直してください。";
}

function screenOperationSubmit(event, form) {
  event.preventDefault();
  var id = form.getAttribute("data-operation-id");
  var target = form.getAttribute("data-target-key") || "";
  if (screenOperationState.pending[id]) { return false; }
  var prior = screenOperationState.completed[id];
  if (prior && !prior.view.resendAllowed) {
    var priorSlot = form.querySelector(".operation-answer");
    if (priorSlot) { priorSlot.setAttribute("data-refused-resend", "true"); }
    return false;
  }
  var body;
  try { body = JSON.parse(form.getAttribute("data-body")); } catch (error) { return false; }
  new FormData(form).forEach(function(value, name) { body[name] = value; });
  var button = form.querySelector('button[type="submit"]');
  if (button) { button.disabled = true; }
  var slot = form.querySelector(".operation-answer");
  if (slot) { slot.removeAttribute("data-refused-resend"); slot.textContent = "送信中…"; }
  var seq = ++screenOperationState.seq;
  screenOperationState.pending[id] = {seq: seq, target: target};
  function send(headers) {
    fetch(form.getAttribute("action"), {
      method: "POST",
      headers: headers,
      body: JSON.stringify(body),
      credentials: "same-origin",
      redirect: "manual"
    }).then(function(response) {
      return response.text().then(function(text) {
        return {ok: response.ok, text: text};
      });
    }).then(function(result) {
      var answer = screenOperationAnswerFromText(result.text, result.ok);
      screenOperationAccept(form, id, seq, target, answer, false);
    }).catch(function() {
      // The transport is not an answer about the write. It stays unknown.
      screenOperationAccept(form, id, seq, target, {status: "unknown", code: "HOST_OUTCOME_UNKNOWN"}, false);
    });
  }
  if (!screenOperationCSRF.delivery) {
    send({"Content-Type": "application/json"});
    return false;
  }
  screenOperationCSRF.ready.then(function(delivery) {
    if (!delivery) { screenOperationNotSent(form, id, seq); return; }
    var headers = {"Content-Type": "application/json"};
    headers[delivery.header] = delivery.token;
    send(headers);
  });
  return false;
}
</script>{{end}}</main>
</body>
</html>
`

const screenOperationFormSource = `
// screenOperationFormsFor materializes, for one selected read row, the request
// fields the declared operation route accepts. The key, expected mutable values
// and expectedVersion are the strings this page currently displays. It does
// not read the database again; a later change must surface as the Host's
// conflict or refusal rather than being hidden by a fresh read.
func screenOperationFormsFor(row readerRow) []screenOperationForm {
	var out []screenOperationForm
	for _, operation := range screenOperations {
		body := map[string]any{}
		complete := true
		for _, field := range operation.Key {
			value, fetched := row[field.Attribute]
			// An empty key input is refused by the Host (KEY_INCOMPLETE); it
			// does not identify the current row, so do not offer it as material.
			if !fetched || value == nil || *value == "" {
				complete = false
				break
			}
			body[field.Name] = *value
		}
		if !complete {
			continue
		}
		expected := map[string]string{}
		var controls []screenOperationControl
		for _, field := range operation.Mutable {
			value, fetched := row[field.Attribute]
			if !fetched || value == nil {
				complete = false
				break
			}
			body[field.Name] = *value
			expected[field.Name] = *value
			controls = append(controls, screenOperationControl{Name: field.Name, Value: *value})
		}
		if !complete {
			continue
		}
		if len(expected) != 0 {
			body["expected"] = expected
		}
		if operation.Versioned {
			value, fetched := row[operation.VersionAttribute]
			// The Host requires the displayed business version
			// (PRECONDITION_REQUIRED); an empty cell is not a version to send.
			if !fetched || value == nil || *value == "" {
				continue
			}
			body["expectedVersion"] = *value
		}
		raw, err := json.Marshal(body)
		if err != nil {
			continue
		}
		out = append(out, screenOperationForm{ID: operation.ID, Route: operation.Route, Body: string(raw), Mutable: controls})
	}
	return out
}
`

// screenAttributesFor returns the Attributes the selected Rules declare as
// visible value columns, in rule order, each named once. This is the page's
// display-column contract and deliberately does not grow to every column a
// Query happens to read.
func screenAttributesFor(rules []Rule) []string {
	var out []string
	seen := map[string]bool{}
	for _, rule := range rules {
		if rule.RelationUnique || rule.NoOverlap || rule.RowComparison {
			continue
		}
		for _, attribute := range []string{rule.Attribute, rule.HighAttribute, rule.LimitAttribute, rule.FloorAttribute, rule.ComparedAttribute} {
			if attribute == "" || seen[attribute] {
				continue
			}
			seen[attribute] = true
			out = append(out, attribute)
		}
	}
	return out
}

// screenProjectionAttributesFor returns every Attribute the Query selected,
// excluding the business keys already shown as key columns. This is the
// internal key/version projection used by /identity and the selected-row
// summary, not the visible table-column contract.
func screenProjectionAttributesFor(reader *Reader) []string {
	if reader == nil {
		return nil
	}
	keys := map[string]bool{}
	for _, key := range reader.KeyAttributes {
		keys[string(key)] = true
	}
	var out []string
	seen := map[string]bool{}
	for _, column := range reader.Columns {
		attribute := string(column.Attribute)
		if attribute == "" || keys[attribute] || seen[attribute] {
			continue
		}
		seen[attribute] = true
		out = append(out, attribute)
	}
	return out
}

// operationScreenField is one operation input and the Attribute on the row
// whose displayed value supplies it. The operation's input name is not
// guessed from the Attribute: the contract's form supplies that spelling.
type operationScreenField struct {
	name      string
	attribute string
}

// operationScreenSpec is one declared operation whose complete key, current
// mutable values and displayed version are all present in a read row this
// screen shows. It is static: no value is captured when the application is
// generated.
type operationScreenSpec struct {
	id               string
	route            string
	versioned        bool
	versionAttribute string
	key              []operationScreenField
	mutable          []operationScreenField
}

// operationScreenSpecs filters the declared operations to the ones this
// screen's reader actually displays every field of. An operation whose key,
// mutable value or required version is not in the read result is not offered
// from this screen; the screen never invents a missing value.
func operationScreenSpecs(operations []Operation, reader *Reader) []operationScreenSpec {
	if reader == nil {
		return nil
	}
	available := make(map[string]bool, len(reader.Columns))
	for _, column := range reader.Columns {
		available[string(column.Attribute)] = true
	}
	var out []operationScreenSpec
	for _, operation := range operations {
		if operation.Create {
			// A create starts from no row; the page links to its entry page.
			continue
		}
		if operation.DetailRelation != "" {
			// The row this screen selects does not show the detail set the
			// operation compares; only the guarded header section offers it.
			continue
		}
		spec := operationScreenSpec{id: operation.ID, route: operation.Route, versioned: operation.Versioned}
		usable := true
		for _, name := range operation.Key {
			attribute, ok := operation.KeyAttributes[name]
			if !ok || !available[string(attribute)] {
				usable = false
				break
			}
			spec.key = append(spec.key, operationScreenField{name: name, attribute: string(attribute)})
		}
		if !usable {
			continue
		}
		for _, name := range operation.Mutable {
			attribute, ok := operation.MutableAttributes[name]
			if !ok || !available[string(attribute)] {
				usable = false
				break
			}
			spec.mutable = append(spec.mutable, operationScreenField{name: name, attribute: string(attribute)})
		}
		if !usable {
			continue
		}
		if operation.Versioned {
			if operation.VersionAttribute == "" || !available[string(operation.VersionAttribute)] {
				continue
			}
			spec.versionAttribute = string(operation.VersionAttribute)
		}
		out = append(out, spec)
	}
	return out
}

// writeScreenOperations emits one table of operations a page can materialize.
func writeScreenOperations(b *bytes.Buffer, name string, specs []operationScreenSpec) {
	fmt.Fprintf(b, "var %s = []screenOperationSpec{\n", name)
	for _, spec := range specs {
		fmt.Fprintf(b, "\t{ID: %s, Route: %s, Versioned: %t, VersionAttribute: %s, Key: []screenOperationField{",
			quote(spec.id), quote(spec.route), spec.versioned, quote(spec.versionAttribute))
		for _, field := range spec.key {
			fmt.Fprintf(b, "{Name: %s, Attribute: %s}, ", quote(field.name), quote(field.attribute))
		}
		b.WriteString("}, Mutable: []screenOperationField{")
		for _, field := range spec.mutable {
			fmt.Fprintf(b, "{Name: %s, Attribute: %s}, ", quote(field.name), quote(field.attribute))
		}
		b.WriteString("}},\n")
	}
	b.WriteString("}\n\n")
}

// writeScreenHandler emits the source of the page handler, its data types and
// the template constant.
//
// The page reads through the same openReader/readRows/evaluate the JSON routes
// use: the answer a person sees on the screen is the answer the command line
// printed, made by the same function rather than by a second renderer.
func writeScreenHandler(b *bytes.Buffer, reader *Reader, rules []Rule, screenPath string, displayAll bool, detailLink *screenDetailLink, operations []Operation) error {
	// A raw string in the generated file holds the template. The emitter
	// carries the delimiter separately so the template's own text needs no
	// escaping.
	const delim = "\x60"

	b.WriteString("// screenData is what the page is given. The columns, the Rules and the\n")
	b.WriteString("// Attributes are decided when the application is generated, so the page\n")
	b.WriteString("// cannot show a column or a Rule this build does not carry.\n")
	b.WriteString("type screenData struct {\n")
	b.WriteString("\tTitle       string\n")
	b.WriteString("\tMeta        []string\n")
	b.WriteString("\tInputs      []screenInput\n")
	b.WriteString("\tSearched    bool\n")
	b.WriteString("\tSelectedToken   string\n")
	b.WriteString("\tSelectedValues  []screenValue\n")
	b.WriteString("\tSelectedMissing bool\n")
	b.WriteString("\t// OperationForms is the operation submission material for the one\n")
	b.WriteString("\t// selected row. It is built from displayed values only, never re-read.\n")
	b.WriteString("\tOperationForms  []screenOperationForm\n")
	b.WriteString("\tDetailColumn    bool\n")
	b.WriteString("\tCoverage    string\n")
	b.WriteString("\tCoverageWhy string\n")
	b.WriteString("\tColumns     []string\n")
	b.WriteString("\t// Keys are the Attributes the persistence mapping names as identifying\n")
	b.WriteString("\t// a row, in the order the mapping lists them. The page shows them before\n")
	b.WriteString("\t// the display position so a person can match a row to the key the\n")
	b.WriteString("\t// command line prints.\n")
	b.WriteString("\tKeys        []string\n")
	b.WriteString("\tRules       []string\n")
	b.WriteString("\tRelations   []screenRelation\n")
	b.WriteString("\tRows        []screenRow\n")
	b.WriteString("\tReasons     []screenRowReason\n")
	b.WriteString("}\n\n")
	b.WriteString("// screenInput is one declared search input shown in the page's GET form.\n")
	b.WriteString("type screenInput struct {\n")
	b.WriteString("\tName     string\n")
	b.WriteString("\tValue    string\n")
	b.WriteString("\tRequired bool\n")
	b.WriteString("}\n\n")
	b.WriteString("// screenValue is one typed Attribute value of the selected row.\n")
	b.WriteString("type screenValue struct {\n")
	b.WriteString("\tAttribute string\n")
	b.WriteString("\tValue     string\n")
	b.WriteString("}\n\n")
	b.WriteString("// screenRowReason is one undecided answer's reason, shown beside the\n")
	b.WriteString("// answer so a reader is not left with a bare word.\n")
	b.WriteString("type screenRowReason struct {\n")
	b.WriteString("\tPosition string\n")
	b.WriteString("\tRule     string\n")
	b.WriteString("\tReason   string\n")
	b.WriteString("}\n\n")
	b.WriteString("// screenRelation is one rule about the relation as a whole and its answer.\n")
	b.WriteString("type screenRelation struct {\n")
	b.WriteString("\tRule   string\n")
	b.WriteString("\tAnswer string\n")
	b.WriteString("\tReason string\n")
	b.WriteString("}\n\n")
	b.WriteString("// screenRow is one row the declared SQL returned: its position, the values the\n")
	b.WriteString("// Rules read, and one answer per Rule.\n")
	b.WriteString("type screenRow struct {\n")
	b.WriteString("\tPosition    string\n")
	b.WriteString("\tKeys        []string\n")
	b.WriteString("\tValues      []string\n")
	b.WriteString("\tAnswers     []screenAnswer\n")
	b.WriteString("\tSelected    bool\n")
	b.WriteString("\tSelectHref  string\n")
	b.WriteString("\tDetailHref  string\n")
	b.WriteString("}\n\n")
	b.WriteString("// screenAnswer is one Rule's answer for one row. State is the same word\n")
	b.WriteString("// evaluate returned, so the screen and the command line cannot disagree.\n")
	b.WriteString("type screenAnswer struct{ State string }\n\n")

	guard := reader.Guard
	if guard != nil {
		// A guarded page carries three more values; every other page is unchanged.
		text := b.String()
		b.Reset()
		b.WriteString(strings.Replace(text, "\tDetailColumn    bool\n",
			"\tDetailColumn    bool\n\t// Guarded is the header operations that compare the detail rows shown here.\n\tGuardedHeader []screenValue\n\tGuardedKey string\n\tGuardedForms []screenOperationForm\n\tGuardedUnavailable []string\n\tGuardedWhy string\n", 1))
	}
	specs := operationScreenSpecs(operations, reader)
	b.WriteString("// screenOperationField names one operation input and the displayed Attribute that supplies it.\n")
	b.WriteString("type screenOperationField struct {\n\tName string\n\tAttribute string\n}\n\n")
	b.WriteString("// screenOperationSpec is one declared operation whose readable material exists in this screen.\n")
	b.WriteString("type screenOperationSpec struct {\n\tID string\n\tRoute string\n\tVersioned bool\n\tVersionAttribute string\n\tKey []screenOperationField\n\tMutable []screenOperationField\n}\n\n")
	b.WriteString("// screenOperationControl is one editable mutable input for the selected row.\n")
	b.WriteString("type screenOperationControl struct {\n\tName string\n\tValue string\n}\n\n")
	b.WriteString("// screenOperationForm is the operation submission material for the selected row.\n")
	b.WriteString("type screenOperationForm struct {\n\tID string\n\tRoute string\n\tBody string\n\tMutable []screenOperationControl\n}\n\n")
	b.WriteString("// screenOperations are the declared operations this screen's reader can materialize from a row.\n")
	writeScreenOperations(b, "screenOperations", specs)
	b.WriteString(screenOperationFormSource)
	if guard != nil {
		b.WriteString("// screenGuardedOperations are the header operations that compare the detail set shown here.\n")
		writeScreenOperations(b, "screenGuardedOperations", guard.specs(operations))
		b.WriteString("var (\n\tscreenGuardedKey = " + quoteAttributes(guard.HeaderKey) + "\n\tscreenGuardedAttributes = " + quoteAttributes(guard.HeaderAttributes) + "\n)\n\n")
		b.WriteString(guardedFormSource())
	}

	displayAttributes := screenAttributesFor(rules)
	if displayAll {
		// The optional detail screen has no Rules to declare columns; its
		// declared result columns are the visible fields. A primary/list
		// screen keeps its Rule-derived display columns unchanged.
		displayAttributes = screenProjectionAttributesFor(reader)
	}
	fmt.Fprintf(b, "// screenAttributes are the Attributes the page prints as visible value columns.\n")
	fmt.Fprintf(b, "var screenAttributes = []string{")
	for i, attribute := range displayAttributes {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "%s", quote(attribute))
	}
	b.WriteString("}\n\n")
	fmt.Fprintf(b, "// screenProjectionAttributes are the selected row's internal typed values.\n")
	fmt.Fprintf(b, "var screenProjectionAttributes = []string{")
	for i, attribute := range screenProjectionAttributesFor(reader) {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "%s", quote(attribute))
	}
	b.WriteString("}\n\n")
	fmt.Fprintf(b, "// screenRules are the row Rules the page answers, in generation order.\n")
	fmt.Fprintf(b, "var screenRules = []string{")
	first := true
	for _, rule := range rules {
		if rule.RelationUnique || rule.NoOverlap || rule.RowComparison {
			continue
		}
		if !first {
			b.WriteString(", ")
		}
		first = false
		fmt.Fprintf(b, "%s", quote(rule.ID))
	}
	b.WriteString("}\n\n")
	fmt.Fprintf(b, "// screenRelationRules are the relation rules the page answers.\n")
	fmt.Fprintf(b, "var screenRelationRules = []string{")
	first = true
	for _, rule := range rules {
		if !rule.RelationUnique && !rule.NoOverlap && !rule.RowComparison {
			continue
		}
		if !first {
			b.WriteString(", ")
		}
		first = false
		fmt.Fprintf(b, "%s", quote(rule.ID))
	}
	b.WriteString("}\n\n")

	// The key columns are decided when the application is generated, so the page
	// cannot show a key this build's mapping did not name.
	b.WriteString("// screenKeyAttributes are the Attributes the persistence mapping names as\n")
	b.WriteString("// identifying a row. The page shows them before the display position.\n")
	b.WriteString("var screenKeyAttributes = []string{")
	firstKey := true
	for _, key := range reader.KeyAttributes {
		if !firstKey {
			b.WriteString(", ")
		}
		firstKey = false
		fmt.Fprintf(b, "%s", quote(string(key)))
	}
	b.WriteString("}\n\n")
	b.WriteString("// screenTemplateSource is the page itself. It follows the DOM contract the\n")
	b.WriteString("// product's own browse page uses, so a browser adapter observes both the\n")
	b.WriteString("// same way: a header row of columns, a row number cell, answer cells carrying\n")
	b.WriteString("// answer-<state>, and a coverage statement.\n")
	templateSource := screenHTML
	if screenPath != "/" {
		templateSource = strings.Replace(templateSource, `action="/"`, `action="`+screenPath+`"`, 1)
	} else {
		for _, operation := range operations {
			if operation.Create {
				const search = `{{if .Inputs}}<form class="search"`
				templateSource = mustReplaceOnce(templateSource, search, `<p class="create"><a href="`+html.EscapeString(operation.Route)+`">New: `+html.EscapeString(operation.ID)+"</a></p>\n"+search)
			}
		}
	}
	if guard != nil {
		var err error
		if templateSource, err = guardedTemplate(templateSource); err != nil {
			return err
		}
	}
	b.WriteString("const screenTemplateSource = " + delim + templateSource + delim + "\n\n")
	b.WriteString("// screenTemplate is the parsed page. It is parsed once at start so a\n")
	b.WriteString("// request cannot decide what the page says.\n")
	b.WriteString("var screenTemplate = template.Must(template.New(\"screen\").Parse(screenTemplateSource))\n\n")
	if detailLink != nil {
		b.WriteString("// screenDetailInputs are the second reader's inputs, in declaration order.\n")
		b.WriteString("var screenDetailInputs = []string{")
		for i, input := range detailLink.Reader.Inputs {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(quote(input.Parameter))
		}
		b.WriteString("}\n\n")
		b.WriteString("// screenDetailBindings map each detail input to the list-row Attribute it takes.\n")
		b.WriteString("var screenDetailBindings = map[string]string{\n")
		for _, input := range detailLink.Reader.Inputs {
			source, ok := detailLink.Bindings[input.Parameter]
			if !ok {
				continue
			}
			fmt.Fprintf(b, "\t%s: %s,\n", quote(input.Parameter), quote(source))
		}
		b.WriteString("}\n\n")
	}

	b.WriteString("// screenPage answers GET / with the rows the declared SQL returns and\n")
	b.WriteString("// every generated Rule's answer beside them.\n")
	b.WriteString("//\n")
	b.WriteString("// A page request with no query parameters is the initial unsearched page: it\n")
	b.WriteString("// shows the GET search form and reads nothing. A request that carries some\n")
	b.WriteString("// parameters but lacks a required input is refused before the database is\n")
	b.WriteString("// opened, and the refusal names the inputs: a page that read with a missing\n")
	b.WriteString("// input would either fail with a raw error or, worse, answer fewer rows than\n")
	b.WriteString("// the request asked for.\n")
	b.WriteString("func screenPage(w http.ResponseWriter, r *http.Request) {\n")
	b.WriteString("\tif r.URL.Path != " + quote(screenPath) + " {\n")
	b.WriteString("\t\thttp.NotFound(w, r)\n")
	b.WriteString("\t\treturn\n")
	b.WriteString("\t}\n")
	b.WriteString("\tif r.Method != http.MethodGet {\n")
	b.WriteString("\t\thttp.Error(w, \"use GET with the declared inputs as query parameters\", http.StatusMethodNotAllowed)\n")
	b.WriteString("\t\treturn\n")
	b.WriteString("\t}\n")
	b.WriteString("\tvalues := map[string]any{}\n")
	b.WriteString("\tfor _, parameter := range readerInputs {\n")
	b.WriteString("\t\tif given, ok := r.URL.Query()[parameter]; ok && len(given) != 0 {\n")
	b.WriteString("\t\t\tvalues[parameter] = given[len(given)-1]\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t}\n")
	b.WriteString("\tnullable := map[string]bool{\n")
	for _, input := range reader.Inputs {
		if input.Nullable {
			fmt.Fprintf(b, "\t\t%s: true,\n", quote(input.Parameter))
		}
	}
	b.WriteString("\t}\n")
	b.WriteString("\tinputs := make([]screenInput, 0, len(readerInputs))\n")
	b.WriteString("\tfor _, parameter := range readerInputs {\n")
	b.WriteString("\t\tvalue := \"\"\n")
	if readerHasInputInitials(reader) {
		// Only an absent URL parameter gets the settings-derived value. An
		// explicit empty or non-empty parameter is already in values and is
		// kept as submitted; the default never overwrites an explicit input.
		b.WriteString("\t\tif given, ok := values[parameter]; ok {\n")
		b.WriteString("\t\t\tvalue = fmt.Sprint(given)\n")
		b.WriteString("\t\t} else if initial, ok := readerInitialValues[parameter]; ok {\n")
		b.WriteString("\t\t\tvalue = initial\n")
		b.WriteString("\t\t}\n")
	} else {
		b.WriteString("\t\tif given, ok := values[parameter]; ok {\n")
		b.WriteString("\t\t\tvalue = fmt.Sprint(given)\n")
		b.WriteString("\t\t}\n")
	}
	b.WriteString("\t\tinputs = append(inputs, screenInput{Name: parameter, Value: value, Required: !nullable[parameter]})\n")
	b.WriteString("\t}\n")
	b.WriteString("\tdata := screenData{\n")
	b.WriteString("\t\tTitle:  " + quote(reader.ID) + ",\n")
	b.WriteString("\t\tInputs: inputs,\n")
	fmt.Fprintf(b, "\t\tMeta: []string{\n")
	fmt.Fprintf(b, "\t\t\t%s,\n", quote("reader: "+reader.ID))
	fmt.Fprintf(b, "\t\t\t%s,\n", quote("database: "+string(reader.Database)))
	fmt.Fprintf(b, "\t\t\t%s,\n", quote("contract: "+string(reader.Contract)))
	fmt.Fprintf(b, "\t\t\t%s,\n", quote("query: "+reader.Query))
	b.WriteString("\t\t},\n")
	b.WriteString("\t}\n")
	b.WriteString("\t// A page request with no query parameters is the initial, unsearched\n")
	b.WriteString("\t// state: it shows the search form and reads nothing. A request that\n")
	b.WriteString("\t// carries some parameters but lacks a required one is still refused\n")
	b.WriteString("\t// below, so a partial search can never become an empty result.\n")
	b.WriteString("\tif len(r.URL.Query()) == 0 && len(readerInputs) != 0 {\n")
	b.WriteString("\t\tw.Header().Set(\"Content-Type\", \"text/html; charset=utf-8\")\n")
	b.WriteString("\t\tif err := screenTemplate.Execute(w, data); err != nil {\n")
	b.WriteString("\t\t\thttp.Error(w, err.Error(), http.StatusInternalServerError)\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t\treturn\n")
	b.WriteString("\t}\n")
	b.WriteString("\tvar missing []string\n")
	b.WriteString("\tfor _, parameter := range readerInputs {\n")
	b.WriteString("\t\tif nullable[parameter] {\n")
	b.WriteString("\t\t\tcontinue\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t\tif _, given := values[parameter]; !given {\n")
	b.WriteString("\t\t\tmissing = append(missing, parameter)\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t}\n")
	b.WriteString("\tif len(missing) != 0 {\n")
	b.WriteString("\t\thttp.Error(w, \"the screen needs these inputs as query parameters: \"+strings.Join(missing, \", \"), http.StatusBadRequest)\n")
	b.WriteString("\t\treturn\n")
	b.WriteString("\t}\n")
	b.WriteString("\tctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)\n")
	b.WriteString("\tdefer cancel()\n")
	b.WriteString("\tdb, err := openReader(ctx)\n")
	b.WriteString("\tif err != nil {\n")
	b.WriteString("\t\thttp.Error(w, err.Error(), http.StatusServiceUnavailable)\n")
	b.WriteString("\t\treturn\n")
	b.WriteString("\t}\n")
	b.WriteString("\tdefer db.Close()\n")
	b.WriteString("\treading, err := readRows(ctx, db, values, nullable)\n")
	b.WriteString("\tif err != nil {\n")
	b.WriteString("\t\thttp.Error(w, err.Error(), http.StatusBadGateway)\n")
	b.WriteString("\t\treturn\n")
	b.WriteString("\t}\n")
	b.WriteString("\trows := reading.Rows\n")
	b.WriteString("\tdata.Searched = true\n")
	b.WriteString("\tdata.Coverage = reading.Coverage\n")
	b.WriteString("\tdata.CoverageWhy = reading.Why\n")
	b.WriteString("\tdata.Columns = screenAttributes\n")
	b.WriteString("\tdata.Keys = screenKeyAttributes\n")
	b.WriteString("\tdata.Rules = screenRules\n")
	if detailLink != nil {
		b.WriteString("\tdata.DetailColumn = true\n")
	}
	b.WriteString("\tselectedToken := \"\"\n")
	b.WriteString("\tif raw := r.URL.Query().Get(\"selected\"); raw != \"\" {\n")
	b.WriteString("\t\tvar parsed map[string]string\n")
	b.WriteString("\t\tif err := json.Unmarshal([]byte(raw), &parsed); err == nil {\n")
	b.WriteString("\t\t\tif canonical, err := json.Marshal(parsed); err == nil {\n")
	b.WriteString("\t\t\t\tselectedToken = string(canonical)\n")
	b.WriteString("\t\t\t\tdata.SelectedToken = selectedToken\n")
	b.WriteString("\t\t\t}\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t}\n")
	b.WriteString("\tmatchedSelection := false\n")
	b.WriteString("\tvar selectedRow readerRow\n")
	b.WriteString("\tselectedRowFound := false\n")
	b.WriteString("\tfor index, row := range rows {\n")
	b.WriteString("\t\tpageRow := screenRow{Position: strconv.Itoa(index + 1)}\n")
	b.WriteString("\t\t// A key the record does not hold is shown as a missing key rather\n")
	b.WriteString("\t\t// than as an empty cell: the page must not suggest a key it did not\n")
	b.WriteString("\t\t// read. That is a fact about the read, not about the row.\n")
	b.WriteString("\t\tfor _, attribute := range screenKeyAttributes {\n")
	b.WriteString("\t\t\tkey := \"not read\"\n")
	b.WriteString("\t\t\tif cell, ok := row[attribute]; ok {\n")
	b.WriteString("\t\t\t\tif cell == nil {\n")
	b.WriteString("\t\t\t\t\tkey = \"NULL\"\n")
	b.WriteString("\t\t\t\t} else {\n")
	b.WriteString("\t\t\t\t\tkey = *cell\n")
	b.WriteString("\t\t\t\t}\n")
	b.WriteString("\t\t\t}\n")
	b.WriteString("\t\t\tpageRow.Keys = append(pageRow.Keys, key)\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t\tif len(screenKeyAttributes) != 0 {\n")
	b.WriteString("\t\t\tkeyValues := map[string]string{}\n")
	b.WriteString("\t\t\tfor i, attribute := range screenKeyAttributes {\n")
	b.WriteString("\t\t\t\tkeyValues[attribute] = pageRow.Keys[i]\n")
	b.WriteString("\t\t\t}\n")
	b.WriteString("\t\t\tif token, err := json.Marshal(keyValues); err == nil {\n")
	b.WriteString("\t\t\t\trowToken := string(token)\n")
	b.WriteString("\t\t\t\tlinkQuery := url.Values{}\n")
	b.WriteString("\t\t\t\tfor _, parameter := range readerInputs {\n")
	b.WriteString("\t\t\t\t\tif given, ok := values[parameter]; ok {\n")
	b.WriteString("\t\t\t\t\t\tlinkQuery.Set(parameter, fmt.Sprint(given))\n")
	b.WriteString("\t\t\t\t\t}\n")
	b.WriteString("\t\t\t\t}\n")
	b.WriteString("\t\t\t\tlinkQuery.Set(\"selected\", rowToken)\n")
	b.WriteString("\t\t\t\tpageRow.SelectHref = " + quote(screenPath+"?") + " + linkQuery.Encode()\n")
	b.WriteString("\t\t\t\tif selectedToken != \"\" && rowToken == selectedToken {\n")
	b.WriteString("\t\t\t\t\tpageRow.Selected = true\n")
	b.WriteString("\t\t\t\t\tmatchedSelection = true\n")
	b.WriteString("\t\t\t\t\tif !selectedRowFound {\n")
	b.WriteString("\t\t\t\t\t\tselectedRow = row\n")
	b.WriteString("\t\t\t\t\t\tselectedRowFound = true\n")
	b.WriteString("\t\t\t\t\t}\n")
	b.WriteString("\t\t\t\t}\n")
	b.WriteString("\t\t\t}\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t\tfor _, attribute := range screenAttributes {\n")
	b.WriteString("\t\t\tvalue := \"NULL\"\n")
	b.WriteString("\t\t\tif cell := row[attribute]; cell != nil {\n")
	b.WriteString("\t\t\t\tvalue = *cell\n")
	b.WriteString("\t\t\t}\n")
	b.WriteString("\t\t\tpageRow.Values = append(pageRow.Values, value)\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t\tif pageRow.Selected {\n")
	b.WriteString("\t\t\tfor i, attribute := range screenKeyAttributes {\n")
	b.WriteString("\t\t\t\tdata.SelectedValues = append(data.SelectedValues, screenValue{Attribute: attribute, Value: pageRow.Keys[i]})\n")
	b.WriteString("\t\t\t}\n")
	b.WriteString("\t\t\tfor _, attribute := range screenProjectionAttributes {\n")
	b.WriteString("\t\t\t\tvalue := \"NULL\"\n")
	b.WriteString("\t\t\t\tif cell := row[attribute]; cell != nil {\n")
	b.WriteString("\t\t\t\t\tvalue = *cell\n")
	b.WriteString("\t\t\t\t}\n")
	b.WriteString("\t\t\t\tdata.SelectedValues = append(data.SelectedValues, screenValue{Attribute: attribute, Value: value})\n")
	b.WriteString("\t\t\t}\n")
	b.WriteString("\t\t}\n")
	if detailLink != nil {
		b.WriteString("\t\tdetailQuery := url.Values{}\n")
		b.WriteString("\t\tdetailComplete := true\n")
		b.WriteString("\t\tfor _, parameter := range screenDetailInputs {\n")
		b.WriteString("\t\t\tsource, ok := screenDetailBindings[parameter]\n")
		b.WriteString("\t\t\tif !ok {\n")
		b.WriteString("\t\t\t\tcontinue\n")
		b.WriteString("\t\t\t}\n")
		b.WriteString("\t\t\tcell, ok := row[source]\n")
		b.WriteString("\t\t\tif !ok || cell == nil {\n")
		b.WriteString("\t\t\t\tdetailComplete = false\n")
		b.WriteString("\t\t\t\tbreak\n")
		b.WriteString("\t\t\t}\n")
		b.WriteString("\t\t\tdetailQuery.Set(parameter, *cell)\n")
		b.WriteString("\t\t}\n")
		b.WriteString("\t\tif detailComplete && len(detailQuery) != 0 {\n")
		b.WriteString("\t\t\tpageRow.DetailHref = \"/detail?\" + detailQuery.Encode()\n")
		b.WriteString("\t\t}\n")
	}
	b.WriteString("\t\tanswers, reasons := evaluate(recordOf(row))\n")
	b.WriteString("\t\tfor _, rule := range screenRules {\n")
	b.WriteString("\t\t\tstate := answers[rule]\n")
	b.WriteString("\t\t\tif state == \"\" {\n")
	b.WriteString("\t\t\t\tstate = \"undecided\"\n")
	b.WriteString("\t\t\t}\n")
	b.WriteString("\t\t\tpageRow.Answers = append(pageRow.Answers, screenAnswer{State: state})\n")
	b.WriteString("\t\t\tif state == \"undecided\" && reasons[rule] != \"\" {\n")
	b.WriteString("\t\t\t\tdata.Reasons = append(data.Reasons, screenRowReason{Position: pageRow.Position, Rule: rule, Reason: reasons[rule]})\n")
	b.WriteString("\t\t\t}\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t\tdata.Rows = append(data.Rows, pageRow)\n")
	b.WriteString("\t}\n")
	b.WriteString("\tif selectedRowFound {\n")
	b.WriteString("\t\tdata.OperationForms = screenOperationFormsFor(selectedRow)\n")
	b.WriteString("\t}\n")
	if guard != nil {
		b.WriteString(guardedPageSource)
	}
	b.WriteString("\tif selectedToken != \"\" && !matchedSelection {\n")
	b.WriteString("\t\tdata.SelectedMissing = true\n")
	b.WriteString("\t}\n")
	hasRelationRules := false
	for _, rule := range rules {
		if rule.RelationUnique || rule.NoOverlap || rule.RowComparison {
			hasRelationRules = true
		}
	}
	if hasRelationRules {
		// The relation answers are decided from the same read as the rows, and
		// their reasons stay visible beside the answer.
		b.WriteString("\trelationAnswers, relationReasons, _ := evaluateRelations(rows, reading.Coverage)\n")
		b.WriteString("\tfor _, rule := range screenRelationRules {\n")
		b.WriteString("\t\tdata.Relations = append(data.Relations, screenRelation{Rule: rule, Answer: relationAnswers[rule], Reason: relationReasons[rule]})\n")
		b.WriteString("\t}\n")
	}
	b.WriteString("\tw.Header().Set(\"Content-Type\", \"text/html; charset=utf-8\")\n")
	b.WriteString("\tif err := screenTemplate.Execute(w, data); err != nil {\n")
	b.WriteString("\t\thttp.Error(w, err.Error(), http.StatusInternalServerError)\n")
	b.WriteString("\t}\n")
	b.WriteString("}\n\n")
	return nil
}

// writeIdentityHandler emits the read-only JSON route that returns each row's
// business key and selected typed values. A caller can take the key and a
// version attribute from this response instead of reading the display position
// or an HTML cell. The response carries no write operation and no answer about
// whether an operation may run.
func writeIdentityHandler(b *bytes.Buffer, reader *Reader) {
	b.WriteString("// identityValue is one typed Attribute value in the read result.\n")
	b.WriteString("type identityValue struct {\n")
	b.WriteString("\tAttribute string  `json:\"attribute\"`\n")
	b.WriteString("\tValue     *string `json:\"value\"`\n")
	b.WriteString("}\n\n")
	b.WriteString("// identityRow is one read row: its display position, its typed key and\n")
	b.WriteString("// every typed value the Query selected. Position is not the key.\n")
	b.WriteString("type identityRow struct {\n")
	b.WriteString("\tPosition string          `json:\"position\"`\n")
	b.WriteString("\tKey      []identityValue `json:\"key\"`\n")
	b.WriteString("\tValues   []identityValue `json:\"values\"`\n")
	b.WriteString("}\n\n")
	b.WriteString("// identityResult is the read-only typed row projection.\n")
	b.WriteString("type identityResult struct {\n")
	b.WriteString("\tReader        string          `json:\"reader\"`\n")
	b.WriteString("\tQuery         string          `json:\"query\"`\n")
	b.WriteString("\tKeyAttributes []string        `json:\"keyAttributes\"`\n")
	b.WriteString("\tCoverage      string          `json:\"coverage\"`\n")
	b.WriteString("\tCoverageWhy   string          `json:\"coverageWhy\"`\n")
	b.WriteString("\tRowCount      int             `json:\"rowCount\"`\n")
	b.WriteString("\tRows          []identityRow   `json:\"rows\"`\n")
	b.WriteString("}\n\n")
	b.WriteString("// identityHandler answers GET /identity with the typed keys and selected\n")
	b.WriteString("// values of the rows the declared SQL read. It never runs a write and\n")
	b.WriteString("// never decides whether any operation is available.\n")
	b.WriteString("func identityHandler(w http.ResponseWriter, r *http.Request) {\n")
	b.WriteString("\tif r.Method != http.MethodGet {\n")
	b.WriteString("\t\thttp.Error(w, \"use GET with the declared inputs as query parameters\", http.StatusMethodNotAllowed)\n")
	b.WriteString("\t\treturn\n")
	b.WriteString("\t}\n")
	b.WriteString("\tvalues := map[string]any{}\n")
	b.WriteString("\tfor _, parameter := range readerInputs {\n")
	b.WriteString("\t\tif given, ok := r.URL.Query()[parameter]; ok && len(given) != 0 {\n")
	b.WriteString("\t\t\tvalues[parameter] = given[len(given)-1]\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t}\n")
	b.WriteString("\tnullable := map[string]bool{\n")
	for _, input := range reader.Inputs {
		if input.Nullable {
			fmt.Fprintf(b, "\t\t%s: true,\n", quote(input.Parameter))
		}
	}
	b.WriteString("\t}\n")
	b.WriteString("\tvar missing []string\n")
	b.WriteString("\tfor _, parameter := range readerInputs {\n")
	b.WriteString("\t\tif nullable[parameter] {\n")
	b.WriteString("\t\t\tcontinue\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t\tif _, given := values[parameter]; !given {\n")
	b.WriteString("\t\t\tmissing = append(missing, parameter)\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t}\n")
	b.WriteString("\tif len(missing) != 0 {\n")
	b.WriteString("\t\thttp.Error(w, \"the identity read needs these inputs as query parameters: \"+strings.Join(missing, \", \"), http.StatusBadRequest)\n")
	b.WriteString("\t\treturn\n")
	b.WriteString("\t}\n")
	b.WriteString("\tctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)\n")
	b.WriteString("\tdefer cancel()\n")
	b.WriteString("\tdb, err := openReader(ctx)\n")
	b.WriteString("\tif err != nil {\n")
	b.WriteString("\t\thttp.Error(w, err.Error(), http.StatusServiceUnavailable)\n")
	b.WriteString("\t\treturn\n")
	b.WriteString("\t}\n")
	b.WriteString("\tdefer db.Close()\n")
	b.WriteString("\treading, err := readRows(ctx, db, values, nullable)\n")
	b.WriteString("\tif err != nil {\n")
	b.WriteString("\t\thttp.Error(w, err.Error(), http.StatusBadGateway)\n")
	b.WriteString("\t\treturn\n")
	b.WriteString("\t}\n")
	b.WriteString("\tresult := identityResult{\n")
	b.WriteString("\t\tReader:        readerID,\n")
	b.WriteString("\t\tQuery:         " + quote(reader.Query) + ",\n")
	b.WriteString("\t\tKeyAttributes: screenKeyAttributes,\n")
	b.WriteString("\t\tCoverage:      reading.Coverage,\n")
	b.WriteString("\t\tCoverageWhy:   reading.Why,\n")
	b.WriteString("\t\tRowCount:      len(reading.Rows),\n")
	b.WriteString("\t\tRows:          make([]identityRow, 0, len(reading.Rows)),\n")
	b.WriteString("\t}\n")
	b.WriteString("\tfor index, row := range reading.Rows {\n")
	b.WriteString("\t\tpageRow := identityRow{Position: strconv.Itoa(index + 1),\n")
	b.WriteString("\t\t\tKey: make([]identityValue, 0, len(screenKeyAttributes)),\n")
	b.WriteString("\t\t\tValues: make([]identityValue, 0, len(screenProjectionAttributes))}\n")
	b.WriteString("\t\tfor _, attribute := range screenKeyAttributes {\n")
	b.WriteString("\t\t\tpageRow.Key = append(pageRow.Key, identityValue{Attribute: attribute, Value: row[attribute]})\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t\tfor _, attribute := range screenProjectionAttributes {\n")
	b.WriteString("\t\t\tpageRow.Values = append(pageRow.Values, identityValue{Attribute: attribute, Value: row[attribute]})\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t\tresult.Rows = append(result.Rows, pageRow)\n")
	b.WriteString("\t}\n")
	b.WriteString("\tw.Header().Set(\"Content-Type\", \"application/json; charset=utf-8\")\n")
	b.WriteString("\tif err := json.NewEncoder(w).Encode(result); err != nil {\n")
	b.WriteString("\t\thttp.Error(w, err.Error(), http.StatusInternalServerError)\n")
	b.WriteString("\t}\n")
	b.WriteString("}\n\n")
}
