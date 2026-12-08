/* Phytosanitary & Fumigation Organizer — the local interface.
 *
 * Every rule lives in the Go package behind /api; this file only reads the
 * answers and draws them. Everything is built with createElement and
 * textContent, never innerHTML: a consignee or a note is whatever the owner
 * typed, and it goes into the page as text. */
(function () {
  "use strict";

  /* ---------- helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  function asOfQuery() {
    var v = byId("asof").value;
    return v ? "&asOf=" + encodeURIComponent(v) : "";
  }

  /* Forms: field names map to JSON keys, "a.b" nests, data-type converts. */
  function readForm(form) {
    var out = {};
    Array.prototype.forEach.call(form.elements, function (field) {
      if (!field.name) return;
      var type = field.getAttribute("data-type");
      var value;
      if (type === "bool") value = field.checked;
      else if (type === "int") value = field.value === "" ? 0 : parseInt(field.value, 10);
      else if (type === "float") value = field.value === "" ? 0 : parseFloat(field.value);
      else value = field.value.trim();
      if (typeof value === "number" && isNaN(value)) value = 0;
      var parts = field.name.split("."), target = out;
      for (var i = 0; i < parts.length - 1; i++) target = target[parts[i]] = target[parts[i]] || {};
      target[parts[parts.length - 1]] = value;
    });
    return out;
  }

  function fillForm(form, obj) {
    Array.prototype.forEach.call(form.elements, function (field) {
      if (!field.name) return;
      var value = field.name.split(".").reduce(function (o, k) { return o == null ? undefined : o[k]; }, obj);
      if (field.getAttribute("data-type") === "bool") { field.checked = !!value; return; }
      var type = field.getAttribute("data-type");
      if ((type === "int" || type === "float") && field.type !== "hidden" && field.tagName !== "SELECT" && !value) {
        field.value = "";
        return;
      }
      field.value = value === undefined || value === null ? "" : String(value);
      if (field.tagName === "SELECT" && field.selectedIndex < 0 && field.options.length) field.selectedIndex = 0;
    });
  }

  function resetForm(form) { form.reset(); fillForm(form, {}); }

  function option(select, value, label) {
    var o = el("option", null, label);
    o.value = value;
    select.appendChild(o);
  }

  function chip(status) {
    var map = { overdue: ["red", "Overdue"], due: ["amber", "Due soon"], later: ["green", "On track"], done: ["", "Done"],
      pass: ["green", "Pass"], fail: ["red", "Fail"], incomplete: ["amber", "Incomplete"] };
    var m = map[status] || ["", status];
    return el("span", "chip " + m[0], m[1]);
  }

  var phytoLabels = { required: "Required", "not-required": "Not required", likely: "Likely — check",
    unlikely: "Unlikely — check", unknown: "Unknown" };
  var triLabels = { yes: "Required", no: "Not required", "": "—" };

  function mini(label, handler, danger) {
    var b = el("button", "mini" + (danger ? " danger" : ""), label);
    b.type = "button";
    b.addEventListener("click", handler);
    return b;
  }

  function td(row, text, className) {
    var cell = el("td", className, text);
    row.appendChild(cell);
    return cell;
  }

  /* ---------- state ---------- */

  var state = null;
  var currentShipment = 0;

  function methodLabel(code) {
    if (!code) return "None";
    for (var i = 0; i < state.methods.length; i++) if (state.methods[i].code === code) return state.methods[i].label;
    return code;
  }

  function loadState() {
    return api("GET", "api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      if (!byId("asof").value) byId("asof").value = s.today;
      fillSelects();
      fillForm(byId("settings-form"), { profile: s.profile, settings: s.settings });
      renderRules();
      renderSchedules();
    });
  }

  function fillSelects() {
    [["t-method", false], ["r-treatment", true], ["c-method", false]].forEach(function (pair) {
      var select = byId(pair[0]), keep = select.value;
      clear(select);
      if (pair[1]) option(select, "", "None");
      state.methods.forEach(function (m) { option(select, m.code, m.label); });
      if (keep) select.value = keep;
    });
    ["t-schedule", "r-schedule"].forEach(function (id) {
      var select = byId(id), keep = select.value;
      clear(select);
      option(select, "", "None");
      state.schedules.forEach(function (s) { option(select, s.id, s.name); });
      select.value = keep;
    });
    var ship = byId("t-ship"), keepShip = ship.value;
    clear(ship);
    option(ship, "0", "Not linked yet");
    state.shipments.forEach(function (s) { option(ship, String(s.id), s.ref); });
    ship.value = keepShip || "0";

    var countries = {}, commodities = {};
    state.rules.forEach(function (r) { if (r.country !== "*") countries[r.country] = 1; if (r.commodity !== "*") commodities[r.commodity] = 1; });
    [["countries", countries], ["commodities", commodities]].forEach(function (pair) {
      var list = byId(pair[0]);
      clear(list);
      Object.keys(pair[1]).sort().forEach(function (v) { var o = el("option"); o.value = v; list.appendChild(o); });
    });
  }

  /* ---------- tabs ---------- */

  function showTab(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) {
      b.setAttribute("aria-pressed", b.getAttribute("data-tab") === name ? "true" : "false");
    });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
    flash("");
    if (name === "board") renderBoard();
    if (name === "treatments") renderTreatments();
  }

  /* ---------- board ---------- */

  function renderBoard() {
    return api("GET", "api/board?x=1" + asOfQuery()).then(function (out) {
      var body = byId("board-table").querySelector("tbody");
      clear(body);
      byId("board-empty").hidden = out.rows.length > 0;
      out.rows.forEach(function (r) {
        var tr = el("tr");
        td(tr, "").appendChild(chip(r.urgency));
        var ship = td(tr, r.ref);
        ship.appendChild(el("span", "sub2", r.commodity + " → " + r.destination));
        td(tr, r.etd || "—");
        td(tr, phytoLabels[r.phyto] || r.phyto);
        var treat = td(tr, r.treatments ? r.logged + " of " + r.treatments + " logged" : "none needed");
        if (r.failing) treat.appendChild(el("span", "sub2", r.failing + " failing its check"));
        if (r.next) {
          var next = td(tr, r.next.label);
          next.appendChild(el("span", "sub2", "by " + r.next.due + " (" + daysText(r.next.days) + ")"));
        } else {
          td(tr, r.note || "Nothing left to do");
        }
        td(tr, "", "acts").appendChild(mini("Open", function () { openShipment(r.id); }));
        body.appendChild(tr);
      });
    }).catch(fail);
  }

  function daysText(days) {
    if (days === 0) return "today";
    if (days < 0) return (-days) + " day" + (days === -1 ? "" : "s") + " late";
    return "in " + days + " day" + (days === 1 ? "" : "s");
  }

  /* ---------- shipment ---------- */

  function newShipment() {
    currentShipment = 0;
    resetForm(byId("shipment-form"));
    byId("s-wood").value = "none";
    byId("s-category").value = "0";
    byId("shipment-title").textContent = "New shipment";
    byId("shipment-delete").hidden = true;
    clear(byId("shipment-detail"));
    showTab("shipment");
  }

  function openShipment(id) {
    currentShipment = id;
    showTab("shipment");
    return loadShipment();
  }

  function loadShipment() {
    if (!currentShipment) return Promise.resolve();
    return api("GET", "api/shipment?id=" + currentShipment + asOfQuery()).then(function (v) {
      fillForm(byId("shipment-form"), v.shipment);
      byId("shipment-title").textContent = "Shipment " + v.shipment.ref;
      byId("shipment-delete").hidden = false;
      renderDetail(v);
    }).catch(fail);
  }

  function renderDetail(v) {
    var root = byId("shipment-detail");
    clear(root);
    var req = v.requirement;

    var reqBlock = el("div", "detail-block noprint");
    reqBlock.appendChild(el("h3", null, "What " + v.shipment.destination + " asks for"));
    var dl = el("dl", "req-grid");
    function row(label, value, basis) {
      dl.appendChild(el("dt", null, label));
      var dd = el("dd", null, value);
      if (basis) dd.appendChild(el("span", "sub2", basis));
      dl.appendChild(dd);
    }
    row("Phytosanitary certificate", phytoLabels[req.phyto] || req.phyto, req.phytoBasis);
    row("Import permit", triLabels[req.importPermit] || "—", req.importPermitBasis);
    if (!req.treatments.length) row("Treatment", "None on record");
    req.treatments.forEach(function (t) {
      var dd = t.methodLabel + (t.scheduleId ? " · schedule " + t.scheduleId : "");
      row("Treatment of " + t.for, dd, t.basis);
      if (t.checkCurrent) dl.lastChild.appendChild(el("span", "basis", "check current rules"));
    });
    row("Additional declaration", req.additionalDeclaration || "None recorded");
    reqBlock.appendChild(dl);
    if (req.notes.length) {
      var ul = el("ul", "req-notes");
      req.notes.forEach(function (n) { ul.appendChild(el("li", null, n)); });
      reqBlock.appendChild(ul);
    }
    root.appendChild(reqBlock);

    var planBlock = el("div", "detail-block noprint");
    planBlock.appendChild(el("h3", null, "Plan to the vessel"));
    if (v.plan.anchor) planBlock.appendChild(el("p", "hint", "Worked back from " + v.plan.anchor + " (" + v.plan.anchorBasis + ")."));
    if (v.plan.note) planBlock.appendChild(el("p", "hint", v.plan.note));
    if (v.plan.milestones.length) {
      var table = el("table", "breakdown board");
      var head = el("tr");
      ["Status", "Step", "Latest date", "When"].forEach(function (h) { head.appendChild(el("th", null, h)); });
      table.appendChild(el("thead")).appendChild(head);
      var tbody = table.appendChild(el("tbody"));
      v.plan.milestones.forEach(function (m) {
        var tr = el("tr");
        td(tr, "").appendChild(chip(m.status));
        td(tr, m.label);
        td(tr, m.due);
        td(tr, m.status === "done" ? "done" : daysText(m.days));
        tbody.appendChild(tr);
      });
      var wrap = el("div", "tablewrap");
      wrap.appendChild(table);
      planBlock.appendChild(wrap);
    }
    root.appendChild(planBlock);

    var certBlock = el("div", "detail-block noprint");
    certBlock.appendChild(el("h3", null, "Treatment certificates for this shipment"));
    if (!v.treatments.length) certBlock.appendChild(el("p", "empty", "None logged. Add them under Treatment certificates."));
    v.treatments.forEach(function (tv) {
      var p = el("p");
      p.appendChild(chip(tv.check.overall));
      p.appendChild(document.createTextNode(" " + tv.treatment.certNo + " · " + methodLabel(tv.treatment.method) + " · " + tv.treatment.date));
      certBlock.appendChild(p);
    });
    root.appendChild(certBlock);

    root.appendChild(renderApplication(v.application));
  }

  function renderApplication(app) {
    var block = el("div", "detail-block");
    block.appendChild(el("h3", "noprint", "Plant-quarantine application"));
    var sheet = el("div", "sheet");
    sheet.appendChild(el("h4", null, "Phytosanitary certificate application — " + app.ref));
    sheet.appendChild(el("p", "draft", "Draft in the fields of the ISPM 12 model certificate. Not an official form: key it into your plant-quarantine office's own system or form."));
    var dl = el("dl");
    app.fields.forEach(function (f) {
      dl.appendChild(el("dt", null, f.label));
      var blank = !f.value;
      dl.appendChild(el("dd", blank && f.required ? "blank" : null, blank ? (f.required ? "missing" : "—") : f.value));
    });
    sheet.appendChild(dl);
    sheet.appendChild(el("h5", null, "Disinfestation and/or disinfection treatment"));
    if (!app.treatments.length) sheet.appendChild(el("p", "empty", "None logged."));
    app.treatments.forEach(function (fields, i) {
      var tdl = el("dl");
      fields.forEach(function (f) {
        tdl.appendChild(el("dt", null, (app.treatments.length > 1 ? "#" + (i + 1) + " " : "") + f.label));
        tdl.appendChild(el("dd", null, f.value || "—"));
      });
      sheet.appendChild(tdl);
    });
    if (app.missing.length) {
      var ul = el("ul", "missing-list");
      app.missing.forEach(function (m) { ul.appendChild(el("li", null, "Missing: " + m)); });
      sheet.appendChild(ul);
    }
    block.appendChild(sheet);
    var buttons = el("div", "btnrow");
    var print = el("button", "btn ghost", "Print the application");
    print.type = "button";
    print.addEventListener("click", function () { window.print(); });
    buttons.appendChild(print);
    var dl2 = el("a", "btn ghost", "Download as text");
    dl2.href = "api/application.txt?id=" + currentShipment;
    buttons.appendChild(dl2);
    block.appendChild(buttons);
    return block;
  }

  function saveShipment(event) {
    event.preventDefault();
    var body = readForm(byId("shipment-form"));
    api("PUT", "api/shipment", body).then(function (saved) {
      currentShipment = saved.id;
      flash("Saved " + saved.ref + ".", "ok");
      return loadState().then(loadShipment);
    }).catch(fail);
  }

  function deleteShipment() {
    if (!currentShipment || !window.confirm("Delete this shipment? Its treatment certificates stay in the log, unlinked.")) return;
    api("DELETE", "api/shipment?id=" + currentShipment).then(function () {
      return loadState().then(function () { showTab("board"); flash("Shipment deleted.", "ok"); });
    }).catch(fail);
  }

  /* ---------- treatments ---------- */

  function parseReadings(text) {
    var out = [];
    text.split(/\n/).forEach(function (line, i) {
      line = line.trim();
      if (!line) return;
      var parts = line.split(/[\s,;]+/);
      var hour = parseFloat(parts[0]), conc = parseFloat(parts[1]);
      if (parts.length < 2 || isNaN(hour) || isNaN(conc)) throw new Error("Gas reading line " + (i + 1) + " should be an hour and a concentration, like \"24 30\".");
      out.push({ hour: hour, gPerM3: conc });
    });
    return out;
  }

  function renderTreatments() {
    return api("GET", "api/treatments").then(function (log) {
      var body = byId("treatment-table").querySelector("tbody");
      clear(body);
      byId("treatment-empty").hidden = log.length > 0;
      log.forEach(function (tv) {
        var t = tv.treatment, tr = el("tr");
        td(tr, "").appendChild(chip(tv.check.overall));
        var cert = td(tr, t.certNo);
        if (t.provider) cert.appendChild(el("span", "sub2", t.provider));
        td(tr, methodLabel(t.method));
        td(tr, t.date);
        td(tr, tv.shipmentRef || "not linked");
        var ul = el("ul", "findings");
        tv.check.findings.forEach(function (f) { ul.appendChild(el("li", f.status, f.item + ": " + f.detail)); });
        td(tr, "").appendChild(ul);
        var acts = td(tr, "", "acts");
        acts.appendChild(mini("Edit", function () {
          fillForm(byId("treatment-form"), t);
          byId("t-readings").value = (t.readings || []).map(function (r) { return r.hour + " " + r.gPerM3; }).join("\n");
          byId("treatment-form").scrollIntoView();
        }));
        acts.appendChild(mini("Delete", function () {
          if (!window.confirm("Delete certificate " + t.certNo + "?")) return;
          api("DELETE", "api/treatment?id=" + t.id).then(renderTreatments).catch(fail);
        }, true));
        body.appendChild(tr);
      });
    }).catch(fail);
  }

  function saveTreatment(event) {
    event.preventDefault();
    var body;
    try {
      body = readForm(byId("treatment-form"));
      body.readings = parseReadings(byId("t-readings").value);
    } catch (err) { fail(err); return; }
    api("PUT", "api/treatment", body).then(function (saved) {
      flash("Saved certificate " + saved.certNo + ".", "ok");
      resetForm(byId("treatment-form"));
      byId("t-readings").value = "";
      byId("t-ship").value = "0";
      return renderTreatments();
    }).catch(fail);
  }

  /* ---------- rules ---------- */

  function renderRules() {
    var body = byId("rule-table").querySelector("tbody");
    clear(body);
    byId("rule-empty").hidden = state.rules.length > 0;
    state.rules.forEach(function (r) {
      var tr = el("tr");
      td(tr, r.country);
      td(tr, r.commodity);
      td(tr, triLabels[r.phyto] || "—");
      td(tr, triLabels[r.importPermit] || "—");
      td(tr, methodLabel(r.treatment) + (r.scheduleId ? " · " + r.scheduleId : ""));
      td(tr, r.checkedOn || "never");
      td(tr, r.source || "—");
      var acts = td(tr, "", "acts");
      acts.appendChild(mini("Edit", function () { fillForm(byId("rule-form"), r); byId("rule-form").scrollIntoView(); }));
      acts.appendChild(mini("Delete", function () {
        if (!window.confirm("Delete this rule?")) return;
        api("DELETE", "api/rule?id=" + r.id).then(loadState).catch(fail);
      }, true));
      body.appendChild(tr);
    });
  }

  function saveRule(event) {
    event.preventDefault();
    api("PUT", "api/rule", readForm(byId("rule-form"))).then(function () {
      flash("Rule saved.", "ok");
      resetForm(byId("rule-form"));
      return loadState();
    }).catch(fail);
  }

  /* ---------- schedules ---------- */

  function minimums(s) {
    var parts = [];
    if (s.minTempC) parts.push("≥ " + s.minTempC + " °C");
    if (s.doseGPerM3) parts.push("dose " + s.doseGPerM3 + " g/m³");
    if (s.exposureHours) parts.push(s.exposureHours + " h");
    if (s.minFinalGPerM3) parts.push("final " + s.minFinalGPerM3 + " g/m³");
    if (s.minCT) parts.push("CT " + s.minCT + " g·h/m³");
    if (s.coreTempC) parts.push("core " + s.coreTempC + " °C");
    if (s.coreMinutes) parts.push(s.coreMinutes + " min");
    return parts.join(" · ") || "none set";
  }

  function renderSchedules() {
    var body = byId("schedule-table").querySelector("tbody");
    clear(body);
    state.schedules.forEach(function (s) {
      var tr = el("tr");
      var name = td(tr, s.name);
      name.appendChild(el("span", "sub2", s.id));
      if (s.checkCurrent) name.appendChild(el("span", "basis", "check current rules"));
      td(tr, methodLabel(s.method));
      td(tr, minimums(s));
      td(tr, s.source || "—");
      var acts = td(tr, "", "acts");
      acts.appendChild(mini("Edit", function () { fillForm(byId("schedule-form"), s); byId("schedule-form").scrollIntoView(); }));
      acts.appendChild(mini("Delete", function () {
        if (!window.confirm("Delete schedule " + s.name + "?")) return;
        api("DELETE", "api/schedule?id=" + encodeURIComponent(s.id)).then(loadState).catch(fail);
      }, true));
      body.appendChild(tr);
    });
  }

  function saveSchedule(event) {
    event.preventDefault();
    api("PUT", "api/schedule", readForm(byId("schedule-form"))).then(function () {
      flash("Schedule saved.", "ok");
      resetForm(byId("schedule-form"));
      return loadState();
    }).catch(fail);
  }

  /* ---------- settings ---------- */

  function saveSettings(event) {
    event.preventDefault();
    api("PUT", "api/settings", readForm(byId("settings-form"))).then(function () {
      flash("Settings saved.", "ok");
      return loadState();
    }).catch(fail);
  }

  /* ---------- wiring ---------- */

  document.querySelectorAll("[data-tab]").forEach(function (b) {
    b.addEventListener("click", function () {
      var name = b.getAttribute("data-tab");
      if (name === "shipment" && !currentShipment) { newShipment(); return; }
      showTab(name);
      if (name === "shipment") loadShipment();
    });
  });
  byId("new-shipment").addEventListener("click", newShipment);
  byId("shipment-form").addEventListener("submit", saveShipment);
  byId("shipment-delete").addEventListener("click", deleteShipment);
  byId("treatment-form").addEventListener("submit", saveTreatment);
  byId("treatment-reset").addEventListener("click", function () { resetForm(byId("treatment-form")); byId("t-readings").value = ""; byId("t-ship").value = "0"; });
  byId("rule-form").addEventListener("submit", saveRule);
  byId("rule-reset").addEventListener("click", function () { resetForm(byId("rule-form")); });
  byId("schedule-form").addEventListener("submit", saveSchedule);
  byId("schedule-reset").addEventListener("click", function () { resetForm(byId("schedule-form")); });
  byId("settings-form").addEventListener("submit", saveSettings);
  byId("asof").addEventListener("change", function () {
    var onShipment = !byId("panel-shipment").hidden;
    if (onShipment) loadShipment(); else renderBoard();
  });

  loadState().then(renderBoard).catch(fail);
})();
