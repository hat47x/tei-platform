package targetgen

// An explicit writer is the only operation with a receipt endpoint. Keep the
// original preconditions in this tab before the first byte of the POST. A
// reload can display a newer version but cannot change the input to a lookup.
const screenRecoveryScript = `
function screenAttemptKey(form) {
  return JSON.stringify(["tei.pending.v1", form.getAttribute("data-operation-id"), form.getAttribute("data-target-key")]);
}

function screenRemember(form, body, headers) {
  try {
    var key = screenAttemptKey(form);
    if (sessionStorage.getItem(key) !== null) { return false; }
    var bytes = crypto.getRandomValues(new Uint8Array(16));
    var attempt = Array.from(bytes, function(v) { return v.toString(16).padStart(2,"0"); }).join("");
    var pending = {attempt: attempt, source: form.getAttribute("data-recovery"), route: form.getAttribute("action"), body: body};
    sessionStorage.setItem(key, JSON.stringify(pending));
    headers["X-Tei-Attempt"] = attempt;
  } catch (error) {
    form.querySelector(".operation-answer").textContent = "このタブに試行を記録できないため送信しませんでした。";
    return false;
  }
  return true;
}

function screenRecoveryResult(form, view) {
  var slot = form.querySelector(".operation-answer");
  var button = form.querySelector(".operation-lookup");
  if (button) { button.remove(); }
  var key = screenAttemptKey(form);
  var pending;
  try {
    if (view.category !== "outcome-unknown" && view.category !== "failed") {
      sessionStorage.removeItem(key);
      slot.removeAttribute("data-lookup-failed");
      return;
    }
    pending = JSON.parse(sessionStorage.getItem(key));
  } catch (error) { return; }
  if (!pending || pending.source !== form.getAttribute("data-recovery") ||
      pending.route !== form.getAttribute("action") || !/^[a-f0-9]{32}$/.test(pending.attempt) || !pending.body) { return; }
  // A receipt for a different selected row must not decorate this form.
  var current = JSON.parse(form.getAttribute("data-body"));
  var sameKey = Object.keys(current).every(function(name) {
    return name === "expected" || name === "expectedVersion" ||
      Object.prototype.hasOwnProperty.call(current.expected || {}, name) || pending.body[name] === current[name];
  });
  if (!sameKey) { return; }
  slot.querySelector(".operation-result-display").textContent = "結果不明: 保存が確定したかどうかを確認できません。現在の表示だけでは判定できません。";
  slot.setAttribute("data-action","lookup-operation");
  slot.setAttribute("data-lookup-unavailable","false");
  slot.querySelector(".operation-result-next").textContent = "保存したときの要求で結果を照会してください。再送はしないでください。";
  button = document.createElement("button");
  button.type = "button";
  button.className = "operation-lookup";
  button.textContent = "保存結果を照会";
  form.appendChild(button);
  button.onclick = function() {
    if (button.disabled) { return; }
    button.disabled = true;
    fetch(pending.route + "/result", {
      method: "POST", credentials: "same-origin", redirect: "error", cache: "no-store",
      headers: {"Content-Type":"application/json", "X-Tei-Attempt":pending.attempt, "X-Tei-Lookup":"1"},
      body: JSON.stringify(pending.body)
    }).then(function(response) {
      return response.json().then(function(result) {
        if (response.status !== 200 || response.headers.get("X-Tei-Attempt") !== pending.attempt) { throw new Error(); }
        return result;
      });
    }).then(function(result) {
      if (result.status !== "applied" || result.code !== "LOOKUP_CONFIRMED" ||
          JSON.stringify(pending) !== sessionStorage.getItem(key)) { throw new Error(); }
      var id = form.getAttribute("data-operation-id");
      var seq = ++screenOperationState.seq;
      var target = form.getAttribute("data-target-key");
      screenOperationState.pending[id] = {seq:seq, target:target};
      screenOperationAccept(form, id, seq, target, {status:"applied"}, false);
    }).catch(function() {
      button.disabled = false;
      slot.setAttribute("data-lookup-failed","true");
      slot.querySelector(".operation-result-next").textContent = "元の保存結果を確認できません。再送せず、照会先と権限を確認してください。";
    });
  };
}

if (typeof document !== "undefined" && document.querySelectorAll) {
  document.querySelectorAll("form.operation[data-recovery]").forEach(function(form) {
    try {
      if (!sessionStorage.getItem(screenAttemptKey(form))) { return; }
    } catch (error) {
      form.querySelector('button[type="submit"]').disabled = true;
      return;
    }
    var id = form.getAttribute("data-operation-id");
    var target = form.getAttribute("data-target-key");
    var seq = ++screenOperationState.seq;
    screenOperationState.pending[id] = {seq:seq, target:target};
    screenOperationAccept(form, id, seq, target, {status:"unknown"}, false);
  });
}
`
