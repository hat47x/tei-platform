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

// An attempt may be given up only when a second one cannot repeat its write
// unseen: the save was answered with a refusal or a failure, the Host was then asked and
// holds no receipt, and the request states the row version it was decided on, so
// at most one of two attempts on that version can apply. The values alone are not
// enough: a save that keeps them leaves the row matching for the next one. An
// unknown outcome never qualifies: nothing answered that save.
function screenRecoveryReleasable(pending) {
  return pending.answered === "not-established" && pending.lookup === "not-recorded" &&
    pending.body.expectedVersion !== undefined;
}

function screenRecoveryResult(form, view, stale) {
  // A late answer to an older operation does not change what is kept, unless it
  // confirms the write: this form sends one attempt at a time, so it is its own.
  if (stale && view.write !== "applied-confirmed") { return; }
  var slot = form.querySelector(".operation-answer");
  var button = form.querySelector(".operation-lookup");
  if (button) { button.remove(); }
  var release = form.querySelector(".operation-release");
  if (release) { release.remove(); }
  var key = screenAttemptKey(form);
  var pending;
  try {
    // Only an answer that settles the write settles the attempt. A conflict or
    // refusal may be the answer to a repeated POST whose first copy wrote.
    if (view.write !== "unknown" && view.write !== "not-established") {
      sessionStorage.removeItem(key);
      slot.removeAttribute("data-lookup-failed");
      return;
    }
    pending = JSON.parse(sessionStorage.getItem(key));
  } catch (error) { return; }
  if (pending && pending.source !== form.getAttribute("data-recovery")) {
    screenRecoveryOtherSource(form, slot, pending);
    return;
  }
  if (!pending || pending.route !== form.getAttribute("action") || !/^[a-f0-9]{32}$/.test(pending.attempt) || !pending.body) { return; }
  // A receipt for a different selected row must not decorate this form.
  var current = JSON.parse(form.getAttribute("data-body"));
  var sameKey = Object.keys(current).every(function(name) {
    return name === "expected" || name === "expectedVersion" ||
      Object.prototype.hasOwnProperty.call(current.expected || {}, name) || pending.body[name] === current[name];
  });
  if (!sameKey) { return; }
  // A failure the Host could not tell from a finished commit is "unknown", not
  // "not-established", and stays. Codes this screen does not know are unknown.
  if (view.write === "not-established" && pending.answered !== "not-established") {
    pending.answered = "not-established";
    try { sessionStorage.setItem(key, JSON.stringify(pending)); } catch (error) { return; }
  }
  if (view.category === "outcome-unknown" || view.category === "failed") {
    slot.querySelector(".operation-result-display").textContent = "結果不明: 保存が確定したかどうかを確認できません。現在の表示だけでは判定できません。";
  }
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
    // The entry that changes the person clears this storage. A page left open
    // still holds the earlier input, so it must not send it any more.
    var kept = null;
    try { kept = sessionStorage.getItem(key); } catch (error) { kept = null; }
    if (kept !== JSON.stringify(pending)) {
      slot.setAttribute("data-lookup-failed","true");
      slot.querySelector(".operation-result-next").textContent = "このタブの試行の記録が変わったため、照会を送っていません。画面を読み直してください。";
      return;
    }
    fetch(pending.route + "/result", {
      method: "POST", credentials: "same-origin", redirect: "error", cache: "no-store",
      headers: {"Content-Type":"application/json", "X-Tei-Attempt":pending.attempt, "X-Tei-Lookup":"1"},
      body: JSON.stringify(pending.body)
    }).then(function(response) {
      return response.json().then(function(result) {
        if (result.status === "unknown" && result.code === "LOOKUP_NOT_RECORDED" &&
            JSON.stringify(pending) === sessionStorage.getItem(key)) {
          pending.lookup = "not-recorded";
          sessionStorage.setItem(key, JSON.stringify(pending));
        }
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
      screenRecoveryOfferRelease(form, key, pending);
    });
  };
  screenRecoveryOfferRelease(form, key, pending);
}

// A receipt is bound to the screen's source revision, so a regenerated screen
// would be told "not recorded" even for a save that applied. It neither looks
// up nor gives up; it says why. A new tab is safe to suggest only while the row
// version and the writer are the same, so at most one of the two saves applies.
function screenRecoveryOtherSource(form, slot, pending) {
  var writer = function(source) { return String(source).slice(0, String(source).lastIndexOf("@") + 1); };
  var guarded = pending.body && pending.body.expectedVersion !== undefined &&
    JSON.parse(form.getAttribute("data-body")).expectedVersion !== undefined &&
    pending.route === form.getAttribute("action") && writer(pending.source) === writer(form.getAttribute("data-recovery"));
  slot.setAttribute("data-source-changed", "true");
  slot.querySelector(".operation-result-next").textContent = "前の保存の後に画面が作り直されたため、この画面では結果を照会できません。" +
    (guarded ? "前の保存が反映されたかどうかは分かりません。続けるときは、新しいタブでこの画面を開き、現在の値を確認してからやり直してください。" :
      "再送せず、保存先の管理者に結果を確認してください。");
}

// Giving up an attempt sends nothing. It reads the page again, forgets the
// attempt, and leaves the next operation to the person and the current values.
function screenRecoveryOfferRelease(form, key, pending) {
  if (!screenRecoveryReleasable(pending) || form.querySelector(".operation-release")) { return; }
  var slot = form.querySelector(".operation-answer");
  slot.querySelector(".operation-result-next").textContent = "Hostに保存の記録はまだありません。前の保存は、この後に反映されることもあります。もう一度照会するか、前の保存を閉じ、読み直した値を確認してからやり直してください。";
  var release = document.createElement("button");
  release.type = "button";
  release.className = "operation-release";
  release.textContent = "前の保存を閉じて、最新の値を読み直す";
  form.appendChild(release);
  release.onclick = function() {
    if (release.disabled) { return; }
    release.disabled = true;
    fetch(window.location.href, {method: "GET", cache: "no-store", credentials: "same-origin"}).then(function(response) {
      if (!response.ok || JSON.stringify(pending) !== sessionStorage.getItem(key)) { throw new Error(); }
      sessionStorage.removeItem(key);
      window.location.reload();
    }).catch(function() {
      release.disabled = false;
      slot.setAttribute("data-release-failed", "true");
      slot.querySelector(".operation-result-next").textContent = "最新の画面を読めないため、前の保存を閉じていません。";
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
