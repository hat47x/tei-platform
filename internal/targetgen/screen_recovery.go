package targetgen

// An explicit writer is the only operation with a receipt endpoint. Keep the
// original preconditions in this tab before the first byte of the POST. A
// reload can display a newer version but cannot change the input to a lookup.
const screenRecoveryScript = screenResumeStorage + `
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
    var row = form.getAttribute("data-recovery-row");
    if (screenUnresolved(pending.source, row)) {
      form.querySelector(".operation-answer").textContent = "保存結果が未確認です。先に結果を照会してください。";
      return false;
    }
    sessionStorage.setItem(key, JSON.stringify(pending));
    try {
      localStorage.setItem("tei.resume.v1." + attempt, JSON.stringify({source:pending.source, row:row}));
    } catch (error) {
      sessionStorage.removeItem(key);
      throw error;
    }
    headers["X-Tei-Resume-Required"] = "2";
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
      var saved = JSON.parse(sessionStorage.getItem(key));
      if (saved && view.category === "confirmed") {
        screenAcknowledge(form.getAttribute("action"), saved.attempt, slot);
      }
      if (saved) { localStorage.removeItem("tei.resume.v1." + saved.attempt); }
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
      if (!sessionStorage.getItem(screenAttemptKey(form))) {
        if (screenUnresolved(form.getAttribute("data-recovery"), form.getAttribute("data-recovery-row"))) {
          form.querySelector('button[type="submit"]').disabled = true;
          form.querySelector(".operation-answer").textContent = "この行には未確認の保存があります。保存結果を照会してください。";
        }
        return;
      }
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

// Browser storage is a locator, never proof. Neither the original inputs nor
// credentials are needed here. Hashes partition the UI, not authorization.
const screenResumeStorage = `
// A result notification is separate from the write. If its delivery is
// uncertain, the same receipt may be shown again; never retry the save.
async function screenAcknowledge(route, attempt, slot) {
  try {
    var reply = await fetch(route + "/result", {
      method:"POST", credentials:"same-origin", cache:"no-store", redirect:"error", keepalive:true,
      headers:{"Content-Type":"application/json","X-Tei-Attempt":attempt,"X-Tei-Lookup":"1"},
      body:JSON.stringify({acknowledge:true})
    });
    var result = await reply.json();
    if (reply.status !== 200 || reply.headers.get("X-Tei-Attempt") !== attempt || result.status !== "acknowledged") {
      throw new Error();
    }
    slot.dataset.acknowledged = "true";
  } catch (error) {
    slot.dataset.acknowledged = "false";
    slot.appendChild(document.createTextNode(" 確認通知が届いたか不明です。一覧に再表示される場合があります。"));
  }
}

function screenResumeEntries(source) {
  var entries = [];
  for (var i = 0; i < localStorage.length; i++) {
    var key = localStorage.key(i);
    if (!/^tei\.resume\.v1\.[0-9a-f]{32}$/.test(key)) { continue; }
    var raw = localStorage.getItem(key);
    var value = JSON.parse(raw);
    if (value && value.source === source && /^[0-9a-f]{64}$/.test(value.row)) {
      entries.push({key:key, raw:raw, attempt:key.slice(-32), row:value.row});
    }
  }
  return entries;
}

function screenUnresolved(source, row) {
  return screenResumeEntries(source).some(function(entry) { return entry.row === row; });
}
`

// This is independent of the selected row and of the presence of a form.
// A resumed confirmation belongs to the attempt, never to the current search.
const screenResumePanel = `
{{range $route, $source := .RecoverySources}}
<section data-recovery-list data-source="{{$source}}" data-route="{{$route}}">
<h2>保存結果の照会</h2>
<p>端末を変えた場合や履歴を消した場合も、ログイン中の本人がこの保存先の記録を確認できます。</p>
<button class="operation-discover" type="button">未確認の保存を探す</button>
<p class="discovery-status" role="status"></p>
<div class="recovery-entries"></div>
</section>
{{end}}
{{if .RecoverySources}}<script>
{{if not .OperationForms}}` + screenResumeStorage + `{{end}}
document.querySelectorAll("[data-recovery-list]").forEach(function(panel) {
  var find = panel.querySelector(".operation-discover");
  var note = panel.querySelector(".discovery-status");
  var rows = panel.querySelector(".recovery-entries");
  var route = panel.dataset.route;
  var busy = false;
  function show(entry) {
    var slot = document.createElement("div");
    slot.className = "operation-answer";
    slot.setAttribute("role", "status");
    slot.dataset.category = "outcome-unknown";
    slot.dataset.resendAllowed = "false";
    // Local hints have not yet been matched to the signed-in subject.
    var label = entry.key ? "このブラウザの試行　" : "試行 " + entry.attempt.slice(-8) + "　";
    slot.textContent = label + "結果不明";
    var button = document.createElement("button");
    button.type = "button";
    button.className = "operation-lookup";
    button.textContent = "保存結果を照会";
    rows.appendChild(slot);
    rows.appendChild(button);
    button.onclick = async function() {
      if (busy || button.disabled) { return; }
      busy = true;
      find.disabled = button.disabled = true;
      try {
        if (entry.key && localStorage.getItem(entry.key) !== entry.raw) { throw new Error(); }
        var response = await fetch(route + "/result", {
          method:"POST", credentials:"same-origin", cache:"no-store", redirect:"error",
          headers:{"Content-Type":"application/json", "X-Tei-Attempt":entry.attempt, "X-Tei-Lookup":"1"},
          body:JSON.stringify({resume:true})
        });
        var result = await response.json();
        if (response.status !== 200 || response.headers.get("X-Tei-Attempt") !== entry.attempt ||
            result.status !== "applied" || result.code !== "LOOKUP_CONFIRMED" ||
            (entry.key && localStorage.getItem(entry.key) !== entry.raw)) { throw new Error(); }
        slot.removeAttribute("data-lookup-failed");
        slot.dataset.category = "confirmed";
        slot.textContent = label + "保存が確定しました。現在の内容は再検索して確認してください。";
        button.remove();
        try {
          localStorage.removeItem("tei.resume.v1." + entry.attempt);
          var form = document.querySelector("form.operation[data-recovery]");
          if (form) {
            var key = screenAttemptKey(form);
            var cached = JSON.parse(sessionStorage.getItem(key));
            if (cached && cached.attempt === entry.attempt) { sessionStorage.removeItem(key); }
          }
        } catch (error) { /* An unavailable browser store cannot undo a confirmed result. */ }
        await screenAcknowledge(route, entry.attempt, slot);
      } catch (error) {
        slot.dataset.lookupFailed = "true";
        slot.textContent = label + "元の保存結果を確認できません。再送せず、照会先と権限を確認してください。";
        button.disabled = false;
      } finally {
        busy = find.disabled = false;
      }
    };
  }
  find.onclick = async function() {
    if (busy) { return; }
    busy = find.disabled = true;
    rows.replaceChildren();
    note.textContent = "未確認の保存を確認しています。";
    try {
      var reply = await fetch(route + "/result", {
        method:"POST", credentials:"same-origin", cache:"no-store", redirect:"error",
        headers:{"Content-Type":"application/json","X-Tei-Lookup":"1"},
        body:JSON.stringify({pending:true})
      });
      var list = await reply.json();
      if (reply.status !== 200 || list.status !== "pending" || !Array.isArray(list.attempts)) { throw new Error(); }
      list.attempts.forEach(function(id) { show({attempt:id}); });
      note.textContent = list.attempts.length ?
        "試行ごとに結果を照会してください。一度に最大100件表示します。" :
        "この保存先で現在照会できる未確認の記録はありません。保存が行われなかったことを示すものではありません。";
    } catch (error) {
      rows.replaceChildren();
      note.textContent = "一覧を取得できません。保存先と現在の権限を確認してください。";
    } finally {
      busy = find.disabled = false;
    }
  };
  try {
    screenResumeEntries(panel.dataset.source).forEach(function(entry) {
      var form = document.querySelector("form.operation[data-recovery]");
      if (form) {
        var sameTab = JSON.parse(sessionStorage.getItem(screenAttemptKey(form)));
        if (sameTab && sameTab.attempt === entry.attempt) { return; }
      }
      show(entry);
    });
  } catch (error) {
    note.textContent = "ブラウザの記録を読み出せません。保存先から一覧を取得できます。";
  }
});
</script>{{end}}
`
