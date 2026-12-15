/* TESDA scholarship enrolment and fund-liquidation packager — the local
 * interface.
 *
 * Every rule lives in the Go package behind /api. This file reads the answers
 * and draws them; it works nothing out for itself, so there is no second copy
 * of the attendance bands, the balance arithmetic or the completeness rules to
 * drift out of step with the one that is tested.
 *
 * Everything is built with createElement and textContent rather than
 * innerHTML. A scholar's name, an address and a receipt number are whatever
 * the operator typed, and they go into the page as text and never as markup.
 */
(function () {
  "use strict";

  var state = null;

  /* ---------- helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) {
    while (node.firstChild) node.removeChild(node.firstChild);
  }

  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
    if (message) window.scrollTo({ top: 0, behavior: "smooth" });
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) {
          var error = new Error((payload && payload.error) || ("the tool returned " + response.status));
          error.payload = payload;
          throw error;
        }
        return payload;
      });
    });
  }

  function pesos(centavos) {
    var negative = centavos < 0;
    var n = Math.abs(centavos);
    var whole = String(Math.floor(n / 100));
    var grouped = "";
    for (var i = 0; i < whole.length; i++) {
      if (i > 0 && (whole.length - i) % 3 === 0) grouped += ",";
      grouped += whole.charAt(i);
    }
    var minor = String(n % 100);
    if (minor.length < 2) minor = "0" + minor;
    return (negative ? "-" : "") + "PHP " + grouped + "." + minor;
  }

  function hoursAndMinutes(minutes) {
    var n = Math.abs(minutes);
    var mm = String(n % 60);
    if (mm.length < 2) mm = "0" + mm;
    return (minutes < 0 ? "-" : "") + Math.floor(n / 60) + " h " + mm + " m";
  }

  var CHIP = {
    present: "good", noted: "note", short: "warn",
    missing: "bad", "not-set": "bad", excess: "bad"
  };

  /* ---------- tabs ---------- */

  function showTab(name) {
    var buttons = document.querySelectorAll(".tabs button");
    for (var i = 0; i < buttons.length; i++) {
      buttons[i].setAttribute("aria-pressed", buttons[i].dataset.tab === name ? "true" : "false");
    }
    var panels = document.querySelectorAll(".panel");
    for (var j = 0; j < panels.length; j++) {
      panels[j].hidden = panels[j].id !== "panel-" + name;
    }
    if (name === "ledger") loadLedger();
  }

  /* ---------- state ---------- */

  function loadState() {
    return api("GET", "/api/state").then(function (payload) {
      state = payload;
      paintState();
      return payload;
    }).catch(function (error) {
      flash(error.message, "bad");
      throw error;
    });
  }

  function paintState() {
    var reference = state.reference;

    byId("layout-notice").textContent = reference.layoutNotice;
    byId("rounding").textContent = reference.rounding;
    byId("data-file").textContent = state.dataFile;
    byId("data-file-full").textContent =
      "Everything this tool knows is in one file: " + state.dataFile +
      ". It holds scholars' names, addresses and whatever identifier you record for them. " +
      "It is written so that only its owner can read it, and it is yours to back up and yours to protect. " +
      "Nothing is sent anywhere: this tool makes no outbound network call of any kind and is connected to " +
      "no TESDA system.";

    var chain = byId("chain-strip");
    if (state.chain.intact) {
      chain.removeAttribute("data-level");
      chain.textContent = state.entries === 0
        ? "Ledger empty. " + reference.vocabulary
        : "Ledger: " + state.entries + " entries, hash chain verified. " + reference.vocabulary;
    } else {
      chain.setAttribute("data-level", "bad");
      chain.textContent = "THE LEDGER'S HASH CHAIN IS BROKEN at entry " +
        state.chain.breaksAt + ". " + state.chain.detail;
    }

    fillSelects();
    paintProvider();
    paintBands();
    paintProgrammes();
    paintScholars();
    paintFunds();
    paintScope();
  }

  function option(value, label) {
    var node = el("option", null, label);
    node.value = value;
    return node;
  }

  function fillSelects() {
    var programmes = state.programmes || [];
    var scholars = state.scholars || [];
    var disbursements = state.disbursements || [];

    function refill(selector, build) {
      var nodes = document.querySelectorAll(selector);
      for (var i = 0; i < nodes.length; i++) {
        var previous = nodes[i].value;
        clear(nodes[i]);
        build(nodes[i]);
        if (previous) nodes[i].value = previous;
      }
    }

    refill("[data-programmes]", function (select) {
      programmes.forEach(function (programme) {
        select.appendChild(option(programme.id, programme.id + " — " + programme.qualification));
      });
      if (!programmes.length) select.appendChild(option("", "no programme declared yet"));
    });

    refill("[data-schemes]", function (select) {
      state.reference.schemes.forEach(function (scheme) {
        select.appendChild(option(scheme.scheme, scheme.label));
      });
    });

    refill("[data-scholars]", function (select) {
      scholars.forEach(function (scholar) {
        select.appendChild(option(scholar.id, scholar.id + " — " + scholar.name));
      });
      if (!scholars.length) select.appendChild(option("", "no scholar enrolled yet"));
    });

    refill("[data-scholars-optional]", function (select) {
      select.appendChild(option("", "the whole programme"));
      scholars.forEach(function (scholar) {
        select.appendChild(option(scholar.id, scholar.id + " — " + scholar.name));
      });
    });

    refill("[data-scholars-or-programme]", function (select) {
      select.appendChild(option("", "the programme (billing statement, trainee report)"));
      scholars.forEach(function (scholar) {
        select.appendChild(option(scholar.id, scholar.id + " — " + scholar.name));
      });
    });

    refill("[data-disbursements]", function (select) {
      disbursements.forEach(function (disbursement) {
        var balance = disbursement.centavos - disbursement.liquidated - disbursement.returned;
        select.appendChild(option(disbursement.ref,
          disbursement.ref + " — " + pesos(disbursement.centavos) +
          " released, " + pesos(balance) + " to account for"));
      });
      if (!disbursements.length) select.appendChild(option("", "no funds recorded yet"));
    });

    refill("[data-outcome-kinds]", function (select) {
      state.reference.outcomeKinds.forEach(function (kind) {
        select.appendChild(option(kind, kind));
      });
    });
  }

  function paintProvider() {
    var form = byId("form-provider");
    Object.keys(state.provider).forEach(function (key) {
      var input = form.querySelector("[name='" + key + "']");
      if (input) input.value = state.provider[key] || "";
    });
  }

  /* ---------- the bands ---------- */

  function paintBands() {
    var holder = byId("bands-rows");
    clear(holder);
    (state.params.bands || []).forEach(function (band, index) {
      holder.appendChild(bandRow(band, index));
    });
    byId("bands-src").value = state.params.bandsSource || "";
    byId("bands-confirmed").checked = !!state.params.bandsConfirmed;

    var mark = byId("bands-state");
    if (state.params.bandsConfirmed) {
      mark.textContent = "confirmed by you";
      mark.style.color = "var(--ok)";
    } else {
      mark.textContent = "not confirmed — every claimable figure is marked unconfirmed and every packet stays a draft";
      mark.style.color = "var(--bad)";
    }
    byId("bands-source").textContent = state.params.bandsSource || "";
  }

  function bandRow(band, index) {
    var row = el("div", "bandrow");

    var minField = el("div", "field");
    minField.appendChild(el("label", null, "Attended at least (%)"));
    var minWrap = el("div", "inp");
    var min = el("input");
    min.type = "number"; min.min = "0"; min.max = "100";
    min.value = band.minPercent; min.dataset.band = "min"; min.dataset.index = index;
    minWrap.appendChild(min); minField.appendChild(minWrap);

    var claimField = el("div", "field");
    claimField.appendChild(el("label", null, "May bill (%)"));
    var claimWrap = el("div", "inp");
    var claim = el("input");
    claim.type = "number"; claim.min = "0"; claim.max = "100";
    claim.value = band.claimPercent; claim.dataset.band = "claim"; claim.dataset.index = index;
    claimWrap.appendChild(claim); claimField.appendChild(claimWrap);

    var noteField = el("div", "field");
    noteField.appendChild(el("label", null, "In your own words"));
    var noteWrap = el("div", "inp");
    var note = el("input");
    note.type = "text"; note.value = band.note || "";
    note.dataset.band = "note"; note.dataset.index = index;
    noteWrap.appendChild(note); noteField.appendChild(noteWrap);

    var remove = el("button", "btn ghost", "Remove");
    remove.type = "button";
    remove.addEventListener("click", function () { row.remove(); });

    row.appendChild(minField);
    row.appendChild(claimField);
    row.appendChild(noteField);
    row.appendChild(remove);
    return row;
  }

  function readBands() {
    var bands = [];
    var rows = byId("bands-rows").querySelectorAll(".bandrow");
    for (var i = 0; i < rows.length; i++) {
      bands.push({
        minPercent: parseInt(rows[i].querySelector("[data-band='min']").value, 10) || 0,
        claimPercent: parseInt(rows[i].querySelector("[data-band='claim']").value, 10) || 0,
        note: rows[i].querySelector("[data-band='note']").value
      });
    }
    return bands;
  }

  /* ---------- lists ---------- */

  function table(columns) {
    var wrap = el("div", "tablewrap");
    var node = el("table", "grid");
    var head = el("thead");
    var headRow = el("tr");
    columns.forEach(function (column) {
      var cell = el("th", column.numeric ? "num" : null, column.label);
      headRow.appendChild(cell);
    });
    head.appendChild(headRow);
    node.appendChild(head);
    var body = el("tbody");
    node.appendChild(body);
    wrap.appendChild(node);
    return { wrap: wrap, body: body };
  }

  function cell(row, text, className) {
    row.appendChild(el("td", className, text));
  }

  function paintProgrammes() {
    var holder = byId("programme-list");
    clear(holder);
    if (!state.programmes.length) {
      holder.appendChild(el("p", "empty", "No programme has been declared yet. Declare one below before enrolling anybody."));
      return;
    }
    var built = table([
      { label: "Reference" }, { label: "Scheme" }, { label: "Qualification" },
      { label: "Required training" }, { label: "Training cost" }, { label: "Funding ref" }
    ]);
    state.programmes.forEach(function (programme) {
      var row = el("tr");
      cell(row, programme.id, "mono");
      cell(row, programme.scheme);
      cell(row, programme.qualification);
      var required = el("td");
      if (programme.requiredMinutes > 0) {
        required.appendChild(el("span", null, hoursAndMinutes(programme.requiredMinutes)));
        required.appendChild(el("span", "sub2",
          (programme.hoursConfirmed ? "confirmed by you · " : "NOT CONFIRMED · ") +
          (programme.hoursBasis || "no basis recorded")));
      } else {
        required.appendChild(el("span", null, "NOT SET"));
        required.appendChild(el("span", "sub2", "no verdict about training hours can be given"));
      }
      row.appendChild(required);
      cell(row, programme.trainingCostCentavos > 0 ? pesos(programme.trainingCostCentavos) : "not entered", "num");
      cell(row, programme.fundingRef || "—");
      built.body.appendChild(row);
    });
    holder.appendChild(built.wrap);
  }

  function paintScholars() {
    var holder = byId("scholar-list");
    clear(holder);
    var summary = byId("attendance-summary");
    clear(summary);
    if (!state.scholars.length) {
      holder.appendChild(el("p", "empty", "No scholar is enrolled yet."));
      summary.appendChild(el("p", "empty", "No scholar is enrolled yet, so there is nowhere to record a session."));
      return;
    }
    var columns = [
      { label: "Reference" }, { label: "Name" }, { label: "Programme" },
      { label: "Enrolled" }, { label: "Training recorded" }, { label: "Standing" }
    ];
    [holder, summary].forEach(function (target) {
      var built = table(columns);
      state.scholars.forEach(function (scholar) {
        var row = el("tr");
        cell(row, scholar.id, "mono");
        cell(row, scholar.name);
        cell(row, scholar.programmeId, "mono");
        cell(row, scholar.enrolledOn, "mono");
        var trained = el("td");
        if (scholar.sessions === 0) {
          trained.appendChild(el("span", "chip bad", "no hours recorded"));
          trained.appendChild(el("span", "sub2", "a missing training record, not nought hours attended"));
        } else {
          trained.appendChild(el("span", null, hoursAndMinutes(scholar.trainedMinutes)));
          trained.appendChild(el("span", "sub2", scholar.sessions + " session(s), " +
            scholar.sessionsWithRef + " naming their sheet, " +
            scholar.firstSession + " to " + scholar.lastSession));
        }
        row.appendChild(trained);
        var standing = el("td");
        if (scholar.withdrawn) {
          standing.appendChild(el("span", "chip warn", "withdrew " + scholar.withdrawnOn));
          standing.appendChild(el("span", "sub2", scholar.withdrawReason || ""));
        } else {
          standing.appendChild(el("span", null, "in training"));
          if (scholar.outcomes && scholar.outcomes.length) {
            standing.appendChild(el("span", "sub2", scholar.outcomes.map(function (outcome) {
              return outcome.kind + " " + outcome.reference;
            }).join("; ")));
          }
        }
        row.appendChild(standing);
        built.body.appendChild(row);
      });
      target.appendChild(built.wrap);
    });
  }

  function paintFunds() {
    var holder = byId("fund-list");
    clear(holder);
    if (!state.disbursements.length) {
      holder.appendChild(el("p", "empty",
        "No release of funds has been recorded. That is a missing record, not a settled account."));
      return;
    }
    var built = table([
      { label: "Reference" }, { label: "Programme" }, { label: "Released" },
      { label: "Amount", numeric: true }, { label: "Liquidated", numeric: true },
      { label: "Returned", numeric: true }, { label: "Balance", numeric: true }
    ]);
    state.disbursements.forEach(function (disbursement) {
      var balance = disbursement.centavos - disbursement.liquidated - disbursement.returned;
      var row = el("tr");
      var reference = el("td", "mono");
      reference.appendChild(el("span", null, disbursement.ref));
      if (disbursement.receipts && disbursement.receipts.length) {
        reference.appendChild(el("span", "sub2", disbursement.receipts.map(function (receipt) {
          return receipt.receiptRef + " " + pesos(receipt.centavos);
        }).join("; ")));
      } else {
        reference.appendChild(el("span", "sub2", "no receipt recorded"));
      }
      row.appendChild(reference);
      cell(row, disbursement.programmeId + (disbursement.scholarId ? " · " + disbursement.scholarId : ""), "mono");
      cell(row, disbursement.releasedOn, "mono");
      cell(row, pesos(disbursement.centavos), "num");
      cell(row, pesos(disbursement.liquidated), "num");
      cell(row, pesos(disbursement.returned), "num");
      var balanceCell = el("td", "num");
      balanceCell.appendChild(el("span", null, pesos(balance)));
      if (balance !== 0) {
        balanceCell.appendChild(el("span", "sub2", "still to account for"));
      }
      row.appendChild(balanceCell);
      built.body.appendChild(row);
    });
    holder.appendChild(built.wrap);
  }

  function paintScope() {
    var reference = state.reference;

    var unsourced = byId("unsourced");
    clear(unsourced);
    reference.unsourced.forEach(function (item) {
      unsourced.appendChild(el("li", null, item));
    });

    var citations = byId("citations");
    clear(citations);
    reference.citations.forEach(function (citation) {
      var box = el("div", "cite");
      box.appendChild(el("h4", null, citation.instrument));
      box.appendChild(el("p", null, citation.what));
      box.appendChild(el("p", "caveat", citation.caveat));
      box.appendChild(el("p", "where", citation.issued + " · " + citation.where));
      citations.appendChild(box);
    });

    var documents = byId("billing-documents");
    clear(documents);
    reference.billingDocuments.forEach(function (document_) {
      var box = el("div", "cite");
      box.appendChild(el("h4", null, document_.name));
      box.appendChild(el("p", null, "Produced by: " + document_.producedBy));
      box.appendChild(el("p", "caveat", document_.thisTool));
      documents.appendChild(box);
    });

    var sections = byId("sections");
    clear(sections);
    reference.sections.forEach(function (section) {
      var box = el("div", "cite");
      box.appendChild(el("h4", null, section.title));
      box.appendChild(el("p", null, section.purpose));
      if (section.columns && section.columns.length) {
        box.appendChild(el("p", "where", "Columns: " + section.columns.join(" · ")));
      }
      sections.appendChild(box);
    });

    var siblings = byId("siblings");
    clear(siblings);
    reference.siblings.forEach(function (sibling) {
      var box = el("div", "cite");
      var heading = el("h4");
      var link = el("a", null, sibling.title);
      link.href = "https://sreenivas-sadhu-prabhakara.github.io/" + sibling.slug + "/";
      link.rel = "noopener";
      heading.appendChild(link);
      box.appendChild(heading);
      box.appendChild(el("p", null, sibling.does));
      siblings.appendChild(box);
    });
  }

  /* ---------- the packet ---------- */

  function loadPacket() {
    var programme = byId("packet-programme").value;
    if (!programme) {
      flash("Declare a programme first — there is nothing to assemble a packet for.", "bad");
      return Promise.resolve();
    }
    var asOf = byId("packet-asof").value;
    var query = "?programme=" + encodeURIComponent(programme) + (asOf ? "&asOf=" + encodeURIComponent(asOf) : "");
    return api("GET", "/api/packet" + query).then(function (packet) {
      paintPacket(packet, query);
    }).catch(function (error) {
      flash(error.message, "bad");
    });
  }

  function paintPacket(packet, query) {
    var verdict = byId("packet-verdict");
    clear(verdict);
    var box = el("div", "verdict " + (packet.complete ? "yes" : "no"));
    box.appendChild(el("span", "v", packet.complete
      ? "Nothing is missing from this packet"
      : packet.blocking.length + " thing(s) missing or unaccounted for"));
    box.appendChild(el("span", "sub", packet.complete
      ? "It can be assembled — as a DRAFT, in this tool's own layout, which is not TESDA's prescribed format."
      : "The packet will not be assembled until every one of these is dealt with. There is no option that overrides this."));
    verdict.appendChild(box);

    var blocking = byId("packet-blocking");
    clear(blocking);
    if (packet.blocking.length) {
      var list = el("ul", "blocking");
      packet.blocking.forEach(function (item) { list.appendChild(el("li", null, item)); });
      blocking.appendChild(list);
    }

    var totals = byId("packet-totals");
    clear(totals);
    if (packet.funds.length) {
      var grid = el("div", "totals");
      [
        ["Released", pesos(packet.totals.released)],
        ["Liquidated", pesos(packet.totals.liquidated) + " · " + packet.totals.receipts + " receipt(s)"],
        ["Returned", pesos(packet.totals.returned)],
        ["Still to account for", pesos(packet.totals.outstanding)]
      ].forEach(function (pair) {
        var tile = el("div", "t");
        tile.appendChild(el("span", "n", pair[1]));
        tile.appendChild(el("span", "l", pair[0]));
        grid.appendChild(tile);
      });
      if (packet.hasClaimable) {
        var claim = el("div", "t");
        claim.appendChild(el("span", "n", pesos(packet.claimableCentavos)));
        claim.appendChild(el("span", "l", "Claimable by the bands" +
          (packet.params.bandsConfirmed ? "" : " — BANDS NOT CONFIRMED")));
        grid.appendChild(claim);
      }
      totals.appendChild(grid);
    }

    var checks = byId("packet-checks");
    clear(checks);
    checks.appendChild(el("h3", "sub", "Every requirement checked, and the rule it came from"));
    checks.appendChild(checkList(packet.checks));

    var scholars = byId("packet-scholars");
    clear(scholars);
    scholars.appendChild(el("h3", "sub", "Scholar by scholar"));
    if (!packet.scholars.length) {
      scholars.appendChild(el("p", "empty", "No scholar is enrolled in this programme."));
    }
    packet.scholars.forEach(function (scholar) {
      var box = el("div", "check");
      var head = el("div", "head");
      head.appendChild(el("span", "item", scholar.scholarId + " — " + scholar.name));
      head.appendChild(el("span", "chip " + (scholar.complete ? "good" : "bad"),
        scholar.complete ? "nothing missing" : scholar.missing.length + " missing"));
      if (scholar.withdrawn) head.appendChild(el("span", "chip warn", "withdrew"));
      box.appendChild(head);
      box.appendChild(el("p", "found", scholar.disposition));
      if (scholar.hasClaimable) {
        box.appendChild(el("p", "found", "Claimable: " + pesos(scholar.claimableCentavos) + " — " + scholar.band));
      }
      box.appendChild(checkList(scholar.checks));
      scholars.appendChild(box);
    });

    var downloads = byId("packet-downloads");
    downloads.hidden = !packet.complete;
    if (packet.complete) {
      byId("dl-packet").href = "/api/packet.txt" + query;
      byId("dl-scholars").href = "/api/scholars.csv" + query;
      byId("dl-funds").href = "/api/funds.csv" + query;
    }

    var draft = byId("packet-draft");
    clear(draft);
    draft.appendChild(el("strong", null, "Every packet this tool produces is a DRAFT. Why:"));
    var reasons = el("ul", "scope");
    packet.draftReasons.forEach(function (reason) { reasons.appendChild(el("li", null, reason)); });
    draft.appendChild(reasons);
  }

  function checkList(checks) {
    var list = el("div", "checks");
    checks.forEach(function (check) {
      var box = el("div", "check");
      var head = el("div", "head");
      head.appendChild(el("span", "item", check.item));
      head.appendChild(el("span", "chip " + (CHIP[check.status] || "note"), check.status));
      if (!check.confirmed) head.appendChild(el("span", "chip warn", "figure not confirmed by you"));
      box.appendChild(head);
      box.appendChild(el("p", "found", check.found));
      var rule = el("p", "rule");
      rule.appendChild(el("b", null, "Rule: "));
      rule.appendChild(document.createTextNode(check.requirement + " "));
      rule.appendChild(el("b", null, "Source: "));
      rule.appendChild(document.createTextNode(check.source));
      if (check.entries && check.entries.length) {
        rule.appendChild(el("b", null, " Ledger entries: "));
        rule.appendChild(document.createTextNode(check.entries.join(", ")));
      }
      box.appendChild(rule);
      list.appendChild(box);
    });
    return list;
  }

  /* ---------- the ledger ---------- */

  function loadLedger() {
    return api("GET", "/api/ledger").then(function (payload) {
      var holder = byId("ledger-table");
      clear(holder);
      if (!payload.entries.length) {
        holder.appendChild(el("p", "empty", "The ledger is empty."));
        return;
      }
      var built = table([
        { label: "#" }, { label: "Recorded (by the tool)" }, { label: "Event date (asserted)" },
        { label: "Entry" }, { label: "Detail" }, { label: "Amount", numeric: true }
      ]);
      payload.entries.forEach(function (entry) {
        var supersededBy = payload.superseded[String(entry.seq)];
        var row = el("tr", supersededBy ? "gone" : null);
        cell(row, entry.seq, "mono");
        cell(row, entry.recordedAt.replace("T", " ").replace("Z", " UTC"), "mono");
        cell(row, entry.eventDate || "—", "mono");
        cell(row, entry.kind);
        var detail = el("td");
        detail.appendChild(el("span", null, describe(entry)));
        if (entry.supersedes) {
          detail.appendChild(el("span", "sub2", "corrects entry " + entry.supersedes + " — " + (entry.reason || "")));
        }
        row.appendChild(detail);
        cell(row, entry.centavos ? pesos(entry.centavos) : "", "num");
        built.body.appendChild(row);
        if (supersededBy) {
          var why = el("tr", "gone");
          var span = el("td", "why", "superseded by entry " + supersededBy);
          span.colSpan = 6;
          why.appendChild(span);
          built.body.appendChild(why);
        }
      });
      holder.appendChild(built.wrap);
    }).catch(function (error) { flash(error.message, "bad"); });
  }

  function describe(entry) {
    var parts = [];
    if (entry.programmeId) parts.push("programme " + entry.programmeId);
    if (entry.scholarId) parts.push("scholar " + entry.scholarId);
    if (entry.qualification) parts.push(entry.qualification);
    if (entry.requiredMinutes) parts.push("requires " + hoursAndMinutes(entry.requiredMinutes));
    if (entry.minutes) parts.push(hoursAndMinutes(entry.minutes));
    if (entry.attendanceRef) parts.push("sheet " + entry.attendanceRef);
    if (entry.disbursementRef) parts.push("disbursement " + entry.disbursementRef);
    if (entry.receiptRef) parts.push("receipt " + entry.receiptRef);
    if (entry.outcomeKind) parts.push(entry.outcomeKind + " " + (entry.outcomeRef || ""));
    if (entry.scholarName) parts.push(entry.scholarName);
    if (entry.particulars) parts.push(entry.particulars);
    if (entry.kind === "void") parts.push(entry.reason || "");
    return parts.join(" · ");
  }

  function verifyNow() {
    return api("GET", "/api/verify").then(function (status) {
      var holder = byId("verify-result");
      clear(holder);
      var box = el("div", "verdict " + (status.intact ? "yes" : "no"));
      box.appendChild(el("span", "v", status.intact ? "Chain verified" : "Chain broken at entry " + status.breaksAt));
      box.appendChild(el("span", "sub", status.detail));
      holder.appendChild(box);
    }).catch(function (error) { flash(error.message, "bad"); });
  }

  /* ---------- appending ---------- */

  function collect(form) {
    var body = { kind: form.dataset.kind };
    var inputs = form.querySelectorAll("input, select");
    for (var i = 0; i < inputs.length; i++) {
      var input = inputs[i];
      var name = input.getAttribute("name");
      if (!name) continue;
      if (input.type === "checkbox") {
        if (input.checked) body[name] = true;
        continue;
      }
      var value = String(input.value).trim();
      if (value === "") continue;
      body[name] = name === "supersedes" ? parseInt(value, 10) : value;
    }
    return body;
  }

  function wireEntryForm(form) {
    form.addEventListener("submit", function (event) {
      event.preventDefault();
      var button = form.querySelector("button[type=submit]");
      button.disabled = true;
      api("POST", "/api/entry", collect(form)).then(function (result) {
        flash("Appended as ledger entry " + result.entry.seq + ". The ledger holds every entry ever made: " +
          "nothing here can be edited or deleted.", "ok");
        form.reset();
        return loadState();
      }).then(function () {
        if (!byId("panel-packet").hidden) return loadPacket();
      }).catch(function (error) {
        flash(error.message, "bad");
      }).then(function () {
        button.disabled = false;
      });
    });
  }

  /* ---------- start ---------- */

  function start() {
    var tabs = document.querySelectorAll(".tabs button");
    for (var i = 0; i < tabs.length; i++) {
      tabs[i].addEventListener("click", function (event) { showTab(event.currentTarget.dataset.tab); });
    }

    var forms = document.querySelectorAll(".entryform");
    for (var j = 0; j < forms.length; j++) wireEntryForm(forms[j]);

    byId("form-provider").addEventListener("submit", function (event) {
      event.preventDefault();
      var form = event.currentTarget;
      var body = {};
      var inputs = form.querySelectorAll("input");
      for (var k = 0; k < inputs.length; k++) body[inputs[k].name] = inputs[k].value.trim();
      api("PUT", "/api/provider", body).then(function (payload) {
        state = payload;
        paintState();
        flash("Saved.", "ok");
      }).catch(function (error) { flash(error.message, "bad"); });
    });

    byId("form-params").addEventListener("submit", function (event) {
      event.preventDefault();
      api("PUT", "/api/params", {
        bands: readBands(),
        bandsSource: byId("bands-src").value.trim(),
        bandsConfirmed: byId("bands-confirmed").checked
      }).then(function (payload) {
        state = payload;
        paintState();
        flash("Bands saved.", "ok");
      }).catch(function (error) { flash(error.message, "bad"); });
    });

    byId("bands-add").addEventListener("click", function () {
      byId("bands-rows").appendChild(bandRow({ minPercent: 0, claimPercent: 0, note: "" },
        byId("bands-rows").children.length));
    });

    byId("packet-refresh").addEventListener("click", loadPacket);
    byId("packet-programme").addEventListener("change", loadPacket);
    byId("verify-now").addEventListener("click", verifyNow);
    byId("ledger-refresh").addEventListener("click", loadLedger);

    loadState().then(function () {
      var today = state.today;
      var dates = document.querySelectorAll("input[type=date]");
      for (var m = 0; m < dates.length; m++) {
        if (!dates[m].value) dates[m].value = today;
      }
      if (state.programmes.length) return loadPacket();
    }).catch(function () { /* the flash has already said so */ });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start);
  } else {
    start();
  }
})();
