// The panel's behaviour. Copy buttons and busy forms are v1's; the rest is what
// a local daemon adds: pairing that starts by itself, a chat preview to compare
// with the phone, and screens that move on when the next thing happens.
(function () {
  "use strict";

  function api(path, body) {
    var options = { headers: { Accept: "application/json" }, credentials: "same-origin" };
    if (body !== undefined) {
      options.method = "POST";
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().catch(function () { return {}; }).then(function (data) {
        if (!response.ok) throw new Error(data.error || t("erro %d", response.status));
        return data;
      });
    });
  }

  function el(tag, cls, text) {
    var node = document.createElement(tag);
    if (cls) node.className = cls;
    if (text !== undefined && text !== null) node.textContent = text;
    return node;
  }

  // ---- copy buttons (v1) ----
  function label(button, text, restoreAfter) {
    button.textContent = text;
    if (restoreAfter) {
      window.setTimeout(function () {
        button.textContent = t("Copiar");
        button.classList.remove("copy--done", "copy--failed");
      }, 2000);
    }
  }
  function copy(text, button) {
    if (!navigator.clipboard) {
      button.classList.add("copy--failed");
      label(button, t("Selecione e copie"), true);
      return;
    }
    navigator.clipboard.writeText(text).then(
      function () { button.classList.add("copy--done"); label(button, t("Copiado"), true); },
      function () { button.classList.add("copy--failed"); label(button, t("Falhou"), true); }
    );
  }
  document.querySelectorAll("[data-copy]").forEach(function (block) {
    var source = block.querySelector("code") || block;
    var button = el("button", "copy", t("Copiar"));
    button.type = "button";
    button.addEventListener("click", function () { copy(source.textContent, button); });
    var snippet = block.closest(".snippet");
    var head = snippet && snippet.querySelector(".snippet__head");
    if (head) { head.appendChild(button); return; }
    if (snippet) { snippet.classList.add("snippet--loose"); snippet.insertBefore(button, block); return; }
    block.parentNode.insertBefore(button, block);
  });

  // ---- busy forms (v1) ----
  document.querySelectorAll("form[data-busy]").forEach(function (form) {
    form.addEventListener("submit", function (event) {
      if (form.dataset.state === "busy") { event.preventDefault(); return; }
      form.dataset.state = "busy";
      var button = form.querySelector("button[type=submit]");
      window.setTimeout(function () {
        if (!button) return;
        button.disabled = true;
        button.textContent = form.getAttribute("data-busy") || t("Aguarde");
        button.insertBefore(el("span", "spinner"), button.firstChild);
      }, 0);
    });
  });

  // ---- one-click client setup ----
  document.querySelectorAll("[data-add-client]").forEach(function (button) {
    button.addEventListener("click", function () {
      var client = button.getAttribute("data-add-client");
      var note = document.querySelector('[data-client-note="' + client + '"]');
      var text = button.textContent;
      button.disabled = true;
      button.textContent = client === "claude-desktop" && button.hasAttribute("data-reopens") ? t("Fechando o Claude e configurando…") : t("Configurando…");
      var add = function (replace) {
        // What the tool may do, when the step asks (the connect flow).
        var level = document.querySelector('input[name="tool-access"]:checked');
        var body = { replace: replace };
        if (level) body.access = level.value;
        return api("/api/clients/" + client, body).then(function (result) {
          if (result.conflict === undefined) return result;
          // Another server already answers to this name, most likely the
          // hosted v1. It is the person's to replace, not the page's.
          var yes = window.confirm(t("O %s já tem um servidor chamado \"whatsapp\", que aponta para:", result.client) + "\n\n" +
            result.conflict + "\n\n" + t("Substituir por este WhatsApp local?") + " " +
            (client === "claude-desktop" ? t("Uma cópia da configuração atual fica guardada.") : t("A configuração antiga é removida do %s.", result.client)));
          if (!yes) throw new Error(t("Nada foi alterado: o servidor que já estava configurado continua lá."));
          return add(true);
        });
      };
      add(false).then(function (result) {
        button.textContent = t("Configurado ✓");
        var step = button.closest(".flowstep");
        var next = step && step.querySelector("[data-step-next]");
        if (next) { next.classList.remove("btn--ghost"); next.focus(); }
        if (note) {
          // The server read the configuration back before answering, so
          // the page can say it is there, and where.
          note.hidden = false;
          note.classList.add("busy--ok");
          note.textContent = (result.where ? t("Conferido: o WhatsApp está na configuração, em %s.", result.where) + " " : "") + {
            "claude-desktop": result.reopened ? t("O Claude Desktop foi fechado e aberto de novo para carregar o WhatsApp.") : t("Agora feche o Claude Desktop por completo e abra de novo."),
            "claude-code": t("Pronto. Agora abra uma sessão nova do Claude Code."),
            "codex": t("Pronto. Agora abra uma conversa nova no Codex."),
            "cursor": t("Pronto. Agora feche o Grok Build e abra de novo."),
            "antigravity": t("Pronto. Agora feche o Antigravity e abra de novo.")
          }[client];
        }
        helpAfter(90);
      }).catch(function (error) {
        button.disabled = false;
        button.textContent = text;
        if (note) { note.hidden = false; note.textContent = error.message; }
      });
    });
  });

  // ---- one step at a time ----
  // The connect flow shows its steps one by one, each with a button to the
  // next. "Ver todos os passos" shows them all at once, for whoever got
  // stuck; without the script, they are all there from the start.
  document.querySelectorAll("ol.flowsteps").forEach(function (list) {
    var steps = Array.prototype.slice.call(list.children);
    if (steps.length < 2) return;
    list.classList.add("flowsteps--one");
    function show(i, focus) {
      steps.forEach(function (step, j) { step.hidden = j !== i; });
      if (!focus) return;
      var title = steps[i].querySelector(".flowstep__title");
      if (title) { title.setAttribute("tabindex", "-1"); title.focus(); }
      list.scrollIntoView({ behavior: "smooth", block: "nearest" });
    }
    function showAll() {
      list.classList.remove("flowsteps--one");
      steps.forEach(function (step) { step.hidden = false; });
      list.querySelectorAll(".flowstep__nav, .flowstep__count").forEach(function (node) { node.remove(); });
    }
    steps.forEach(function (step, i) {
      step.setAttribute("data-step", String(i + 1));
      var count = el("p", "flowstep__count", t("Passo %d de %d", i + 1, steps.length));
      step.insertBefore(count, step.firstChild);
      var nav = el("div", "actions flowstep__nav");
      if (i < steps.length - 1) {
        // A step with its own button (Adicionar ao …, Criar a chave) keeps it
        // the main one until it has worked. A key the next steps need holds
        // them until it exists.
        var own = step.querySelector("[data-add-client], form[data-create-key]");
        var next = el("button", own ? "btn btn--ghost" : "btn", t("Próximo passo"));
        next.type = "button";
        next.setAttribute("data-step-next", "");
        next.addEventListener("click", function () { show(i + 1, true); });
        if (step.querySelector("form[data-key-required]")) {
          next.disabled = true;
          var why = el("p", "muted flowstep__hold", t("Crie a chave para seguir."));
          why.setAttribute("data-key-hold", "");
          nav.appendChild(why);
          // Signing in instead needs no key: the next step is free, and it
          // shows its keyless version (the style swaps them).
          var pick = step.querySelector("[data-entry-pick]");
          if (pick) {
            var chosen = function () {
              if (step.hasAttribute("data-key-ready")) return;
              var login = pick.querySelector("input[value=login]").checked;
              next.disabled = !login;
              next.classList.toggle("btn--ghost", !login);
              why.hidden = login;
            };
            pick.addEventListener("change", chosen);
            chosen();
          }
        }
        nav.appendChild(next);
      }
      if (i > 0) {
        var back = el("button", "btn btn--ghost", t("Passo anterior"));
        back.type = "button";
        back.addEventListener("click", function () { show(i - 1, true); });
        nav.appendChild(back);
      }
      var all = el("button", "btn btn--quiet btn--small", t("Ver todos os passos"));
      all.type = "button";
      all.addEventListener("click", showAll);
      nav.appendChild(all);
      step.appendChild(nav);
    });
    list.addEventListener("flowsteps:all", showAll);
    show(0, false);
  });

  // ---- a key made in the connect flow ----
  // The server mode's key for a tool, made without leaving the steps: it is
  // shown once and written into every snippet that holds its placeholder.
  document.querySelectorAll("form[data-create-key]").forEach(function (form) {
    form.addEventListener("submit", function (event) {
      event.preventDefault();
      var button = form.querySelector("button[type=submit]");
      var note = form.querySelector("[data-key-note]");
      var text = button.textContent;
      button.disabled = true;
      button.textContent = t("Criando a chave…");
      note.hidden = true;
      fetch(form.action, {
        method: "POST", credentials: "same-origin", headers: { Accept: "application/json" },
        body: new URLSearchParams(new FormData(form))
      }).then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (data) {
          if (!response.ok || !data.key) throw new Error(data.error || t("erro %d", response.status));
          return data;
        });
      }).then(function (made) {
        keyMade(form, made.key);
      }).catch(function (error) {
        button.disabled = false;
        button.textContent = text;
        note.hidden = false;
        note.textContent = error.message;
      });
    });
  });
  function keyMade(form, key) {
    var placeholder = form.getAttribute("data-placeholder");
    var scope = form.closest("ol.flowsteps") || document;
    form.hidden = true;
    var shown = form.nextElementSibling;
    if (shown && shown.hasAttribute("data-key-made")) {
      shown.querySelector("[data-key-value]").textContent = key;
      shown.hidden = false;
    }
    if (placeholder) {
      scope.querySelectorAll("pre code").forEach(function (code) {
        if (code.textContent.indexOf(placeholder) >= 0) code.textContent = code.textContent.split(placeholder).join(key);
      });
    }
    scope.querySelectorAll("[data-key-pending]").forEach(function (node) { node.hidden = true; });
    scope.querySelectorAll("[data-key-filled]").forEach(function (node) { node.hidden = false; });
    var step = form.closest(".flowstep");
    if (!step) return;
    step.setAttribute("data-key-ready", "");
    step.querySelectorAll("[data-key-hold]").forEach(function (node) { node.remove(); });
    var next = step.querySelector("[data-step-next]");
    if (next) { next.disabled = false; next.classList.remove("btn--ghost"); next.focus(); }
  }

  // ---- waiting for a client ----
  // The daemon stamps every client that talks to it, so the page only has to
  // ask. Polling stops after about ten minutes: by then a reload is honest.
  var waiting = document.querySelector("[data-wait-client='true']");
  if (waiting) {
    var polls = 0;
    var watch = window.setInterval(function () {
      if (++polls > 150) { window.clearInterval(watch); return; }
      api("/api/state").then(function (state) {
        if (state.clients_live > 0) { window.clearInterval(watch); window.location.reload(); }
      }).catch(function () {});
    }, 4000);
  }

  // ---- not connecting ----
  // When the tool takes a while to connect, the page offers the other way:
  // Claude setting itself up, from a prompt that also tests the connection.
  var helpTimer = 0;
  function helpAfter(seconds) {
    var help = document.querySelector("[data-wait-help]");
    if (!help) return;
    window.clearTimeout(helpTimer);
    helpTimer = window.setTimeout(function () { help.hidden = false; }, seconds * 1000);
  }
  helpAfter(150);
  document.querySelectorAll("[data-open-manual]").forEach(function (button) {
    button.addEventListener("click", function () {
      var manual = document.querySelector("[data-desktop-manual]");
      if (!manual) return;
      // The manual way sits in the first step, maybe hidden by now.
      var list = manual.closest("ol.flowsteps");
      if (list) list.dispatchEvent(new CustomEvent("flowsteps:all"));
      manual.open = true;
      manual.scrollIntoView({ behavior: "smooth", block: "start" });
    });
  });

  // ---- celebration ----
  // A "ta-da" and confetti when a tool connects: made here, with no files.
  function fanfare() {
    var Ctx = window.AudioContext || window.webkitAudioContext;
    if (!Ctx) return;
    try {
      var ctx = new Ctx();
      if (ctx.state === "suspended" && ctx.resume) ctx.resume();
      var out = ctx.createGain();
      out.gain.value = 0.18;
      out.connect(ctx.destination);
      var now = ctx.currentTime + 0.03;
      // A short pickup, then a held major chord.
      var notes = [
        [392.0, 0, 0.12], [523.25, 0.13, 0.9], [659.25, 0.13, 0.9], [783.99, 0.13, 0.9], [1046.5, 0.16, 0.85]
      ];
      notes.forEach(function (n) {
        var osc = ctx.createOscillator();
        var filter = ctx.createBiquadFilter();
        var gain = ctx.createGain();
        osc.type = "sawtooth";
        osc.frequency.value = n[0];
        filter.type = "lowpass";
        filter.frequency.value = 2400;
        var start = now + n[1], end = start + n[2];
        gain.gain.setValueAtTime(0.0001, start);
        gain.gain.exponentialRampToValueAtTime(0.5, start + 0.02);
        gain.gain.exponentialRampToValueAtTime(0.25, start + 0.15);
        gain.gain.exponentialRampToValueAtTime(0.0001, end);
        osc.connect(filter);
        filter.connect(gain);
        gain.connect(out);
        osc.start(start);
        osc.stop(end + 0.05);
      });
      window.setTimeout(function () { ctx.close && ctx.close(); }, 1600);
    } catch (e) {}
  }
  function confetti() {
    if (window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    var canvas = el("canvas", "confetti");
    canvas.setAttribute("aria-hidden", "true");
    document.body.appendChild(canvas);
    var ratio = window.devicePixelRatio || 1;
    var w = window.innerWidth, h = window.innerHeight;
    canvas.width = w * ratio;
    canvas.height = h * ratio;
    var g = canvas.getContext("2d");
    g.scale(ratio, ratio);
    // The brand's greens and gold.
    var colours = ["#2fc9a0", "#0b6b5d", "#4adcb4", "#e5b53a", "#f2d27a", "#ffffff"];
    var pieces = [];
    for (var i = 0; i < 170; i++) {
      var fromLeft = i % 2 === 0;
      pieces.push({
        x: fromLeft ? -10 : w + 10,
        y: h * (0.55 + Math.random() * 0.3),
        vx: (fromLeft ? 1 : -1) * (4 + Math.random() * 9),
        vy: -(9 + Math.random() * 10),
        size: 5 + Math.random() * 6,
        spin: Math.random() * Math.PI,
        vspin: (Math.random() - 0.5) * 0.3,
        colour: colours[i % colours.length]
      });
    }
    var started = Date.now();
    (function frame() {
      var age = Date.now() - started;
      g.clearRect(0, 0, w, h);
      g.globalAlpha = age > 2600 ? Math.max(0, 1 - (age - 2600) / 900) : 1;
      pieces.forEach(function (p) {
        p.vy += 0.32;
        p.vx *= 0.985;
        p.x += p.vx;
        p.y += p.vy;
        p.spin += p.vspin;
        g.save();
        g.translate(p.x, p.y);
        g.rotate(p.spin);
        g.fillStyle = p.colour;
        g.fillRect(-p.size / 2, -p.size / 4, p.size, p.size / 2);
        g.restore();
      });
      if (age < 3500) window.requestAnimationFrame(frame);
      else canvas.remove();
    })();
  }
  function celebrate(sound) {
    if (sound) fanfare();
    confetti();
  }
  try {
    if (window.sessionStorage.getItem("celebrate") === "1" && document.querySelector("[data-connected]")) {
      window.sessionStorage.removeItem("celebrate");
      celebrate(false);
    }
  } catch (e) {}

  // ---- waiting for one tool ----
  // The connect flow's last step: the page turns into "connected" once the
  // tool it is about connects after the page was opened, or, for any other
  // tool, once one that was not here before does.
  var waitTool = document.querySelector("[data-wait-tool]");
  if (waitTool) {
    var toolClient = waitTool.getAttribute("data-wait-tool");
    var knownClients = (waitTool.getAttribute("data-wait-known") || "").split(" ").filter(Boolean);
    var waitSince = Number(waitTool.getAttribute("data-wait-since") || 0) * 1000;
    // Claude Desktop's chats come as claude-ai; its Code tab, as
    // local-agent-mode-….
    // Grok Build, the Cursor renamed, may still come as cursor.
    var prefixes = toolClient === "claude-ai" ? ["claude-ai", "local-agent-mode"] : toolClient === "cursor" ? ["cursor", "grok"] : [toolClient];
    var waitResult = document.querySelector("[data-wait-result]");
    var connected = false;
    var checkTool = function () {
      return api("/api/state").then(function (state) {
        var hit = (state.clients || []).some(function (c) {
          if (!toolClient) return knownClients.indexOf(c.name) < 0;
          return prefixes.some(function (p) { return c.name.indexOf(p) === 0; }) && Date.parse(c.last_seen) >= waitSince;
        });
        if (hit && !connected) {
          connected = true;
          window.clearInterval(toolWatch);
          window.clearTimeout(helpTimer);
          // The fanfare plays here, where the person already clicked:
          // a page that just loaded may not make sound yet.
          celebrate(true);
          try { window.sessionStorage.setItem("celebrate", "1"); } catch (e) {}
          window.setTimeout(function () {
            window.location.replace(window.location.pathname + "?conectado=1");
          }, 1800);
        }
        return hit;
      });
    };
    // It keeps asking while the page is open: asking the app on this
    // computer costs nothing, and a connection can take a while.
    var toolWatch = window.setInterval(function () { checkTool().catch(function () {}); }, 4000);
    var checkButton = document.querySelector("[data-wait-check]");
    if (checkButton) {
      checkButton.addEventListener("click", function () {
        checkButton.disabled = true;
        checkTool().then(function (hit) {
          if (hit || !waitResult) return;
          waitResult.hidden = false;
          waitResult.textContent = t("Ainda não vi %s se conectar. Se a ferramenta já respondeu com o seu WhatsApp, pode pular este passo.", waitTool.getAttribute("data-wait-who") || "");
        }).catch(function (error) {
          if (waitResult) { waitResult.hidden = false; waitResult.textContent = error.message; }
        }).then(function () { checkButton.disabled = false; });
      });
    }
  }

  // ---- language ----
  // The first screen's buttons and the choice in Configurações: kept in
  // config.json, and the page comes back in the new language.
  // byPointer is whether the last choice came from a mouse or a finger,
  // rather than the keyboard.
  var byPointer = false;
  document.addEventListener("pointerdown", function () { byPointer = true; }, true);
  document.addEventListener("keydown", function () { byPointer = false; }, true);
  function chooseLanguage(code, controls) {
    var note = document.querySelector("[data-language-note]");
    controls.forEach(function (c) { c.disabled = true; });
    return api("/api/idioma", { language: code }).then(function () {
      // The page comes back where it was; when the choice was made with the
      // keyboard, with the focus on the language chosen. Not after a click,
      // where the focus would keep its tooltip open.
      var anchored = false;
      try {
        if (byPointer) window.sessionStorage.removeItem("language-focus");
        else window.sessionStorage.setItem("language-focus", code);
        // Where the chosen control sits on the screen: theme.js puts it back
        // there before the new page shows (the text above it changes height,
        // so the scroll position alone would not do).
        var chosen = controls.filter(function (c) {
          return (c.getAttribute("data-language-pick") !== null ? c.getAttribute("data-language-pick") : c.value) === code;
        })[0];
        if (chosen) {
          var box = (chosen.closest("label") || chosen).getBoundingClientRect();
          window.sessionStorage.setItem("language-anchor", JSON.stringify({ code: code, top: box.top }));
          anchored = true;
        }
      } catch (e) {}
      // A navigation rather than a reload: browsers that cross-fade between
      // pages do it for a navigation, never for a reload. Without the
      // fragment, which would only scroll this page instead of loading it.
      // With nothing stored to find the place again, a reload at least
      // keeps the scroll.
      if (anchored) window.location.replace(window.location.pathname + window.location.search);
      else window.location.reload();
    }).catch(function (error) {
      controls.forEach(function (c) { c.disabled = false; });
      if (note) { note.hidden = false; note.textContent = error.message; }
    });
  }
  var picks = Array.prototype.slice.call(document.querySelectorAll("[data-language-pick]"));
  picks.forEach(function (button) {
    button.addEventListener("click", function () {
      if (button.getAttribute("aria-pressed") === "true") return;
      picks.forEach(function (b) { b.setAttribute("aria-pressed", b === button ? "true" : "false"); });
      chooseLanguage(button.getAttribute("data-language-pick"), picks);
    });
  });
  var radios = Array.prototype.slice.call(document.querySelectorAll("[data-language]"));
  radios.forEach(function (input) {
    input.addEventListener("change", function () { chooseLanguage(input.value, radios); });
  });
  var refocus = null;
  try {
    refocus = window.sessionStorage.getItem("language-focus");
    window.sessionStorage.removeItem("language-focus");
  } catch (e) {}
  if (refocus !== null) {
    picks.concat(radios).some(function (control) {
      var code = control.getAttribute("data-language-pick");
      if (code === null) code = control.value;
      if (code !== refocus) return false;
      control.focus({ preventScroll: true });
      return true;
    });
  }

  // ---- pairing ----
  var pairing = document.querySelector("[data-pairing]");
  if (pairing) {
    var parts = {
      qr: pairing.querySelector("[data-pair-qr]"),
      code: pairing.querySelector("[data-pair-code]"),
      sync: pairing.querySelector("[data-pair-sync]"),
      error: pairing.querySelector("[data-pair-error]")
    };
    var img = pairing.querySelector("[data-qr]");
    var wait = pairing.querySelector("[data-qr-wait]");
    var lastQR = -1;
    var usingPhone = false;

    function showOnly(name) {
      Object.keys(parts).forEach(function (key) { parts[key].hidden = key !== name; });
    }
    function start(phone) {
      return api("/api/pair", phone ? { phone: phone } : {}).catch(function (error) {
        showOnly("error");
        pairing.querySelector("[data-error-text]").textContent = error.message;
      });
    }
    function render(state) {
      if (state.account && state.account.authenticated && state.pairing.state !== "syncing") {
        window.location.reload();
        return;
      }
      var p = state.pairing;
      switch (p.state) {
        case "qr":
          showOnly("qr");
          if (p.qr_version !== lastQR) {
            lastQR = p.qr_version;
            img.src = "/api/pair/qr.png?v=" + lastQR;
            img.hidden = false;
            wait.hidden = true;
          }
          break;
        case "code":
          showOnly("code");
          pairing.querySelector("[data-code-wait]").hidden = true;
          pairing.querySelector("[data-code-ready]").hidden = false;
          pairing.querySelector("[data-code]").textContent = p.code || "";
          break;
        case "syncing":
          showOnly("sync");
          // Paired: the next step connects Claude while the history keeps
          // arriving in the background.
          if (state.account && state.account.authenticated) window.location.reload();
          break;
        case "error":
          showOnly("error");
          pairing.querySelector("[data-error-text]").textContent = state.pairing_error || t("Não foi possível conectar agora. Clique em Tentar de novo.");
          break;
        case "done":
          window.location.reload();
          return;
        case "idle":
        case "cancelled":
          // Nothing running: start, so the QR code is simply there.
          if (!usingPhone) start();
          break;
        default:
          // Starting: keep showing whichever way the person chose.
          showOnly(usingPhone ? "code" : "qr");
      }
    }
    function poll() {
      api("/api/state").then(render).catch(function () {}).then(function () { window.setTimeout(poll, 1500); });
    }

    pairing.querySelector("[data-pair-phone-toggle]").addEventListener("click", function () {
      var form = pairing.querySelector("[data-pair-phone]");
      form.hidden = !form.hidden;
      if (!form.hidden) pairing.querySelector("[data-pair-phone-input]").focus();
    });
    pairing.querySelector("[data-pair-phone-go]").addEventListener("click", function (event) {
      var phone = pairing.querySelector("[data-pair-phone-input]").value;
      usingPhone = true;
      event.target.disabled = true;
      // The code takes a few seconds to come back from WhatsApp; say so
      // instead of leaving the old QR code, or a transient state, on screen.
      showOnly("code");
      pairing.querySelector("[data-code-wait]").hidden = false;
      pairing.querySelector("[data-code-ready]").hidden = true;
      api("/api/pair/cancel", {}).then(function () { return start(phone); }).then(function () { event.target.disabled = false; });
    });
    pairing.querySelector("[data-pair-back]").addEventListener("click", function () {
      usingPhone = false;
      lastQR = -1;
      img.hidden = true;
      wait.hidden = false;
      showOnly("qr");
      api("/api/pair/cancel", {}).then(function () { return start(); });
    });
    pairing.querySelector("[data-pair-retry]").addEventListener("click", function () {
      usingPhone = false;
      showOnly("qr");
      start();
    });
    poll();
  }

  // ---- chat preview ----
  // The ten latest chats, drawn like the phone's list, and the last messages of
  // the one selected: enough to see at a glance that what arrives here is what
  // the phone shows.
  var preview = document.querySelector("[data-chats]");
  if (preview) {
    var palette = ["#128c7e", "#b8860b", "#e0654a", "#8e5bd8", "#d6a01b", "#2c9f6a", "#c2477f", "#6b8e23"];
    var list = preview.querySelector("[data-chat-list]");
    var countPill = preview.querySelector("[data-chats-count]");
    var thread = preview.querySelector("[data-thread]");
    var threadTitle = preview.querySelector("[data-thread-title]");
    var threadMeta = preview.querySelector("[data-thread-meta]");
    var threadAvatar = preview.querySelector("[data-thread-avatar]");
    var historyNote = preview.querySelector("[data-history-note]");
    var chats = [];
    var selected = null;
    var shown = "";

    function color(key) {
      var h = 0;
      for (var i = 0; i < key.length; i++) h = (h * 31 + key.charCodeAt(i)) >>> 0;
      return palette[h % palette.length];
    }
    function initial(name) {
      var m = (name || "").match(/[\p{L}\p{N}]/u);
      return m ? m[0].toUpperCase() : "#";
    }
    function paintAvatar(node, name, key) {
      node.textContent = initial(name);
      node.style.background = color(key);
    }
    function when(iso) {
      var d = new Date(iso), now = new Date();
      if (d.toDateString() === now.toDateString()) return d.toLocaleTimeString(document.documentElement.lang, { hour: "2-digit", minute: "2-digit" });
      if (new Date(now.getTime() - 86400000).toDateString() === d.toDateString()) return t("Ontem");
      if (now - d < 6 * 86400000) return d.toLocaleDateString(document.documentElement.lang, { weekday: "long" });
      return d.toLocaleDateString(document.documentElement.lang, { day: "2-digit", month: "2-digit", year: "2-digit" });
    }
    var mediaLabels = { image: "📷 " + t("Foto"), video: "🎥 " + t("Vídeo"), audio: "🎤 " + t("Áudio"), document: "📄 " + t("Documento"), sticker: t("Figurinha"), location: "📍 " + t("Localização"), live_location: "📍 " + t("Localização em tempo real"), contact: "👤 " + t("Contato"), poll: "📊 " + t("Enquete") };
    function mediaText(media, text) {
      var lbl = mediaLabels[media] || (media ? t("Mídia") : "");
      if (lbl && text && text.charAt(0) !== "[") return lbl + " · " + text;
      return lbl || text;
    }
    function firstName(name) {
      return /^\+/.test(name) ? name : name.split(" ")[0];
    }

    function renderChats() {
      list.textContent = "";
      countPill.textContent = chats.length ? (chats.length === 1 ? t("1 conversa") : t("%d conversas", chats.length)) : t("nenhuma ainda");
      if (!chats.length) {
        list.appendChild(el("li", "empty", t("Nenhuma conversa guardada ainda. Assim que o celular mandar o histórico, elas aparecem aqui.")));
        return;
      }
      chats.forEach(function (c) {
        var li = el("li");
        var row = el("button", "chat" + (selected && selected.jid === c.jid ? " chat--on" : ""));
        row.type = "button";
        var av = el("span", "avatar");
        paintAvatar(av, c.name, c.jid);
        row.appendChild(av);
        var main = el("span", "chat__main");
        var top = el("span", "chat__top");
        top.appendChild(el("span", "chat__name", c.name));
        top.appendChild(el("span", "chat__time" + (c.unread ? " chat__time--unread" : ""), when(c.at)));
        var bottom = el("span", "chat__bottom");
        var prefix = c.last_from_me ? t("Você") + ": " : (c.group && c.last_sender ? firstName(c.last_sender) + ": " : "");
        bottom.appendChild(el("span", "chat__last", prefix + mediaText(c.last_media, c.last_text)));
        if (c.unread) bottom.appendChild(el("span", "chat__badge", String(c.unread)));
        else if (c.pinned) bottom.appendChild(el("span", "chat__pin", "📌"));
        main.appendChild(top);
        main.appendChild(bottom);
        row.appendChild(main);
        row.addEventListener("click", function () { select(c); });
        li.appendChild(row);
        list.appendChild(li);
      });
    }

    function bubble(m, showWho) {
      var b = el("div", "bubble" + (m.from_me ? " bubble--me" : ""));
      if (showWho && !m.from_me && m.sender) b.appendChild(el("span", "bubble__who", m.sender));
      if (m.media) b.appendChild(el("div", "bubble__media", mediaLabels[m.media] || t("Mídia")));
      if (m.text && m.text.charAt(0) !== "[") b.appendChild(el("div", "bubble__text", m.text));
      if (m.transcript) {
        var tr = el("div", "bubble__transcript", m.transcript);
        if (m.transcript_corrected) tr.title = t("Corrigida pelo contexto da conversa");
        b.appendChild(tr);
      }
      b.appendChild(el("span", "bubble__time", new Date(m.at).toLocaleTimeString(document.documentElement.lang, { hour: "2-digit", minute: "2-digit" })));
      return b;
    }

    function select(c) {
      if (!selected || selected.jid !== c.jid) {
        historyNote.hidden = true;
        shown = "";
      }
      selected = c;
      renderChats();
      threadTitle.textContent = c.name;
      paintAvatar(threadAvatar, c.name, c.jid);
      loadThread();
    }
    function loadThread() {
      if (!selected) return;
      var c = selected;
      api("/api/chats/" + encodeURIComponent(c.jid)).then(function (data) {
        if (selected !== c) return;
        // Redraw only when something changed, so a refresh does not jump the
        // scroll position under the reader.
        var key = data.messages.map(function (m) { return m.id; }).join(",");
        if (key !== shown) {
          shown = key;
          thread.textContent = "";
          var lastDay = "";
          data.messages.forEach(function (m) {
            var day = new Date(m.at).toLocaleDateString(document.documentElement.lang, { day: "2-digit", month: "long", year: "numeric" });
            if (day !== lastDay) { thread.appendChild(el("div", "thread__day", day)); lastDay = day; }
            thread.appendChild(bubble(m, c.group));
          });
          if (!data.messages.length) thread.appendChild(el("div", "empty", t("Nenhuma mensagem desta conversa ainda.")));
          thread.scrollTop = thread.scrollHeight;
        }
        threadMeta.textContent = (c.messages === 1 ? t("1 mensagem guardada") : t("%s mensagens guardadas", c.messages.toLocaleString(document.documentElement.lang))) +
          (data.oldest ? ", " + t("desde %s", new Date(data.oldest).toLocaleDateString(document.documentElement.lang, { day: "2-digit", month: "short", year: "numeric" })) : "") +
          " · " + (data.messages.length === 1 ? t("a última aqui") : t("as últimas %d aqui", data.messages.length));
      }).catch(function (error) { thread.textContent = error.message; });
    }

    function requestHistory(chat, button, note) {
      button.disabled = true;
      api("/api/history", chat ? { chat_jid: chat } : {}).then(function (data) {
        note.hidden = false;
        note.textContent = data.started
          ? t("Pedido enviado ao celular. As mensagens mais antigas chegam em até um minuto; a tela se atualiza sozinha.")
          : t("Já há um pedido de histórico em andamento. Assim que ele terminar, dá para pedir de novo.");
        watchHistory(button, note);
      }).catch(function (error) {
        button.disabled = false;
        note.hidden = false;
        note.textContent = error.message;
      });
    }
    function watchHistory(button, note) {
      var tries = 0;
      var timer = window.setInterval(function () {
        if (++tries > 90) { window.clearInterval(timer); button.disabled = false; return; }
        api("/api/chats").then(function (data) {
          var job = data.history;
          if (job && job.finished_at) {
            window.clearInterval(timer);
            button.disabled = false;
            var failed = job.failures ? Object.keys(job.failures).length : 0;
            note.textContent = job.messages_added
              ? (job.messages_added === 1 ? t("Chegou 1 mensagem mais antiga.") : t("Chegaram %s mensagens mais antigas.", job.messages_added.toLocaleString(document.documentElement.lang)))
              : failed
                ? t("O celular não respondeu. Confira se ele está com internet e tente de novo.")
                : t("O celular não tinha mensagens mais antigas para mandar.");
            refresh();
          } else if (job) {
            note.textContent = t("Buscando… %d de %s, %s até agora.", job.chats_done,
              job.chats.length === 1 ? t("1 conversa") : t("%d conversas", job.chats.length),
              job.messages_added === 1 ? t("1 mensagem nova") : t("%s mensagens novas", job.messages_added.toLocaleString(document.documentElement.lang)));
          }
        }).catch(function () {});
      }, 3000);
    }

    var oneChat = preview.querySelector("[data-history-chat]");
    oneChat.addEventListener("click", function () { if (selected) requestHistory(selected.jid, oneChat, historyNote); });
    var allChats = document.querySelector("[data-history-all]");
    if (allChats) allChats.addEventListener("click", function () { requestHistory("", allChats, document.querySelector("[data-history-all-note]")); });

    function refresh() {
      api("/api/chats").then(function (data) {
        chats = data.chats;
        if (selected) {
          var still = chats.filter(function (c) { return c.jid === selected.jid; })[0];
          selected = still || selected;
        }
        renderChats();
        if (!selected && chats.length) select(chats[0]);
        else loadThread();
      }).catch(function (error) {
        list.textContent = "";
        list.appendChild(el("li", "empty", error.message));
      });
    }
    refresh();
    window.setInterval(refresh, 15000);
  }

  // The connection, followed in the background: every two seconds while it
  // is on its way, every ten otherwise. The Status tab's alert changes in
  // place; a page that shows the connection refreshes when it moves on,
  // unless the person is in the middle of something there.
  var live = document.querySelector("[data-live]");
  if (live) {
    var liveKey = live.getAttribute("data-live");
    var liveTone = live.getAttribute("data-live-tone");
    var liveBusy = live.hasAttribute("data-live-busy");
    var showsSync = !!document.querySelector("[data-sync]");
    var reloading = false;

    var showTone = function (tone) {
      var tab = live.querySelector("[data-nav-status]");
      if (!tab) return;
      var mark = tab.querySelector(".nav__alert");
      var said = tab.querySelector(".sr-only");
      if (tone === "ok") {
        if (mark) mark.remove();
        if (said) said.remove();
        return;
      }
      if (!mark) {
        said = el("span", "sr-only", t("Atenção:") + " ");
        mark = el("span", "nav__alert", "!");
        mark.setAttribute("aria-hidden", "true");
        tab.insertBefore(said, tab.querySelector(".nav__label"));
        tab.appendChild(mark);
      }
      mark.classList.toggle("nav__alert--warn", tone === "warn");
    };

    var undisturbed = function () {
      var active = document.activeElement;
      if (active && /^(INPUT|TEXTAREA|SELECT)$/.test(active.tagName)) return false;
      if (document.querySelector("form[data-state=busy]")) return false;
      var open = window.location.hash.length > 1 && document.getElementById(window.location.hash.slice(1));
      return !(open && open.classList.contains("overlay"));
    };

    var follow = function () {
      window.setTimeout(function () {
        if (document.hidden || reloading) { follow(); return; }
        api("/api/pulse").then(function (pulse) {
          liveBusy = pulse.busy;
          if (showsSync && (pulse.key !== liveKey || pulse.tone !== liveTone) && undisturbed()) {
            reloading = true;
            window.location.reload();
            return;
          }
          if (pulse.tone !== liveTone) {
            liveTone = pulse.tone;
            showTone(liveTone);
          }
        }).catch(function () {}).then(follow);
      }, liveBusy ? 2000 : 10000);
    };
    follow();
  }

  // The first history sync may still be arriving after pairing.
  var syncing = document.querySelector("[data-sync-note]");
  if (syncing) {
    var syncWatch = window.setInterval(function () {
      api("/api/state").then(function (state) {
        if (state.arriving) {
          syncing.querySelector("[data-sync-count]").textContent = (state.arriving_count || 0).toLocaleString(document.documentElement.lang);
        } else {
          window.clearInterval(syncWatch);
          syncing.textContent = t("Histórico recebido.");
          syncing.classList.remove("busy");
        }
      }).catch(function () {});
    }, 3000);
  }
})();

// Inside the desktop app: links leave for the browser and settings save as
// they change.
(function () {
  "use strict";
  if (!document.documentElement.hasAttribute("data-app")) return;

  function post(path, body) {
    return fetch(path, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json", Accept: "application/json" }, body: JSON.stringify(body || {}) })
      .then(function (r) {
        return r.json().catch(function () { return {}; }).then(function (data) {
          if (!r.ok) throw new Error(data.error || t("erro %d", r.status));
          return data;
        });
      });
  }

  // The window shows only the panel: anything on the web opens in the
  // browser, the way a link in any other app does.
  document.addEventListener("click", function (event) {
    var link = event.target.closest && event.target.closest("a[href]");
    if (!link) return;
    var href = link.getAttribute("href");
    // The support address too (the logs dialog): the window opens no mail
    // program by itself.
    if (!/^(https?:\/\/|mailto:)/i.test(href)) return;
    event.preventDefault();
    post("/api/abrir", { url: href }).catch(function () {});
  });

  document.querySelectorAll("[data-setting]").forEach(function (input) {
    input.addEventListener("change", function () {
      var body = {};
      body[input.getAttribute("data-setting")] = input.checked;
      var note = input.closest(".card__body, .wizard-shell, body").querySelector("[data-setting-note]");
      input.disabled = true;
      post("/api/configuracoes", body).then(function () {
        if (note) note.hidden = true;
      }).catch(function (error) {
        input.checked = !input.checked;
        if (note) { note.hidden = false; note.textContent = error.message; }
      }).then(function () { input.disabled = false; });
    });
  });

  var folder = document.querySelector("[data-open-folder]");
  if (folder) folder.addEventListener("click", function () { post("/api/abrir-pasta").catch(function () {}); });
})();

// Updates, in the desktop app and on a server: the card in Configurações and
// the banner on every page show the same state, asked for every minute so a
// version found in the background appears without a reload.
(function () {
  "use strict";
  function el(tag, cls) {
    var node = document.createElement(tag);
    if (cls) node.className = cls;
    return node;
  }
  function post(path, body) {
    return fetch(path, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json", Accept: "application/json" }, body: JSON.stringify(body || {}) })
      .then(function (r) {
        return r.json().catch(function () { return {}; }).then(function (data) {
          if (!r.ok) throw new Error(data.error || t("erro %d", r.status));
          return data;
        });
      });
  }

  var card = document.querySelector("[data-update]");
  var banner = document.querySelector("[data-update-banner]");
  if (!card && !banner) return;
  // On a server the page cannot install: it shows the command to run there.
  var server = (card || banner).hasAttribute("data-update-server");
  var timer = null;
  var DISMISSED = "wamcp-update-dismissed";

  function today() { return new Date().toISOString().slice(0, 10); }
  function dismissed(version) {
    try { return window.localStorage.getItem(DISMISSED) === version + "@" + today(); } catch (e) { return false; }
  }

  function describe(u) {
    switch (u.state) {
      case "checking": return t("Procurando uma versão nova…");
      case "current": return t("Você já tem a versão mais recente.");
      case "available": return t("A versão %s está disponível. O aplicativo será reiniciado após a instalação.", u.latest);
      case "downloading": return t("Baixando a versão %s…", u.latest) + " " + (u.progress || 0) + "%";
      case "ready": return t("Versão %s pronta. O app está reiniciando.", u.latest);
      case "manual": return t("A versão %s está disponível. Neste sistema, ela é instalada pelo pacote: baixe e instale como da primeira vez.", u.latest);
      case "unsupported": return t("Esta é uma versão de desenvolvimento (%s), que não se atualiza sozinha.", u.current);
      case "error": return t("Não foi possível atualizar agora. Clique em Procurar atualização para tentar de novo.");
    }
    return "";
  }

  // The card: under the installed version, a line for where it stands; a
  // new version gets its own green box instead, with its name, what changed
  // and how to get it. The page draws the same thing on first load.
  function status(u) {
    switch (u.state) {
      case "current": return { tone: "ok", text: t("Você já tem a versão mais recente.") };
      case "checking": return { tone: "", text: t("Procurando uma versão nova…") };
      case "unsupported": return { tone: "", text: t("Esta é uma versão de desenvolvimento (%s), que não se atualiza sozinha.", u.current) };
      // What went wrong stays in the log: the line says what to click.
      case "error": return { tone: "error", text: server ? t("Não foi possível procurar uma versão nova agora. Clique em Procurar atualização para tentar de novo.") : t("Não foi possível atualizar agora. Clique em Procurar atualização para tentar de novo.") };
    }
    return null;
  }
  function setStatus(s) {
    var line = card && card.querySelector("[data-update-status]");
    if (!line) return;
    line.hidden = !s;
    if (!s) return;
    line.className = "update-status" + (s.tone ? " update-status--" + s.tone : "");
    line.querySelector("[data-update-status-text]").textContent = s.text;
  }
  function found(u) {
    if (server) return u.state === "available";
    return u.state === "available" || u.state === "manual" || u.state === "downloading" || u.state === "ready";
  }
  // What the box says on the computer, under the version's name.
  function note(u) {
    switch (u.state) {
      case "available": return t("O aplicativo será reiniciado após a instalação.");
      case "manual": return t("Neste sistema, ela é instalada pelo pacote: baixe e instale como da primeira vez.");
      case "downloading": return t("Baixando a versão %s…", u.latest) + " " + (u.progress || 0) + "%";
      case "ready": return t("Versão %s pronta. O app está reiniciando.", u.latest);
    }
    return "";
  }

  function renderCard(u) {
    if (!card) return;
    setStatus(status(u));
    var box = card.querySelector("[data-update-found]");
    if (!box) return;
    box.hidden = !found(u);
    if (box.hidden) return;
    var latest = box.querySelector("[data-update-latest]");
    if (latest) latest.textContent = u.latest || "";
    var text = box.querySelector("[data-update-text]");
    if (text) {
      text.textContent = note(u);
      text.hidden = !text.textContent;
    }
    var install = box.querySelector("[data-update-install]");
    if (install) {
      install.hidden = u.state !== "available";
      install.disabled = false;
    }
    var page = box.querySelector("[data-update-page]");
    if (page) {
      page.hidden = !(u.state === "manual" && u.page);
      if (u.page) page.href = u.page;
    }
  }

  function renderBanner(u) {
    if (!banner) return;
    var shown = (u.state === "available" || u.state === "manual") ? !dismissed(u.latest) : (u.state === "downloading" || u.state === "ready");
    if (server) shown = u.state === "available" && !dismissed(u.latest);
    banner.hidden = !shown;
    if (!shown) return;
    var text = banner.querySelector("[data-update-banner-text]");
    if (server) {
      text.textContent = t("O WhatsApp MCP %s está disponível.", u.latest);
      return;
    }
    var install = banner.querySelector("[data-update-banner-install]");
    var page = banner.querySelector("[data-update-banner-page]");
    install.hidden = u.state === "manual";
    page.hidden = u.state !== "manual";
    if (u.page) page.href = u.page;
    if (u.state === "available") {
      text.textContent = t("O WhatsApp MCP %s está disponível. O aplicativo será reiniciado após a instalação.", u.latest);
      install.disabled = false;
      install.textContent = t("Atualizar agora");
    } else if (u.state === "manual") {
      text.textContent = t("O WhatsApp MCP %s está disponível. Baixe e instale o pacote novo.", u.latest);
    } else {
      text.textContent = describe(u);
      install.disabled = true;
    }
  }

  function render(u) {
    renderCard(u);
    renderBanner(u);
    window.clearTimeout(timer);
    // Follow a download closely; otherwise look again in a minute.
    timer = window.setTimeout(poll, (u.state === "checking" || u.state === "downloading" || u.state === "ready") ? 1000 : 60000);
  }
  function poll() {
    fetch("/api/atualizacao", { credentials: "same-origin" }).then(function (r) { return r.json(); }).then(render).catch(function () {
      timer = window.setTimeout(poll, 60000);
    });
  }

  function busy(button, label) {
    button.disabled = true;
    button.textContent = label;
    var spin = el("span", "spinner");
    spin.setAttribute("aria-hidden", "true");
    button.insertBefore(spin, button.firstChild);
  }
  function install(button) {
    busy(button, t("Atualizando…"));
    post("/api/atualizacao/instalar").then(render).catch(function (e) {
      button.disabled = false;
      button.textContent = t("Tentar de novo");
      var text = (banner && !banner.hidden) ? banner.querySelector("[data-update-banner-text]") : card && card.querySelector("[data-update-text]");
      if (text) { text.textContent = t("Não foi possível atualizar agora. Clique em Tentar de novo."); text.hidden = false; }
    });
  }

  if (card) {
    var check = card.querySelector("[data-update-check]");
    check.addEventListener("click", function () {
      busy(check, t("Procurando…"));
      setStatus(status({ state: "checking" }));
      // The answer comes back once GitHub has replied: a new version, or
      // none, or why it could not be asked.
      post("/api/atualizacao/verificar").then(render).catch(function (e) {
        setStatus({ tone: "error", text: server ? t("Não foi possível procurar uma versão nova agora. Clique em Procurar atualização para tentar de novo.") : t("Não foi possível atualizar agora. Clique em Procurar atualização para tentar de novo.") });
      }).then(function () {
        check.disabled = false;
        check.textContent = t("Procurar atualização");
      });
    });
    var cardInstall = card.querySelector("[data-update-install]");
    if (cardInstall) cardInstall.addEventListener("click", function () { install(cardInstall); });
  }
  if (banner) {
    var bannerInstall = banner.querySelector("[data-update-banner-install]");
    if (bannerInstall) bannerInstall.addEventListener("click", function () { install(bannerInstall); });
    banner.querySelector("[data-update-banner-close]").addEventListener("click", function () {
      banner.hidden = true;
      fetch("/api/atualizacao", { credentials: "same-origin" }).then(function (r) { return r.json(); }).then(function (u) {
        try { window.localStorage.setItem(DISMISSED, u.latest + "@" + today()); } catch (e) {}
      }).catch(function () {});
    });
  }
  poll();
})();
