/* Supplier Price Compare (Landed) — the local interface.
 *
 * Every figure on this page comes from the Go binary serving it; nothing is
 * worked out here, because money arithmetic in a browser float is how a
 * comparison tool quietly picks the wrong supplier. This file renders, reads
 * forms and posts them back.
 *
 * Note on <option>: every option this file builds is given an explicit value.
 * An <option> without one submits its own label text, which has already turned
 * a placeholder reading "— not allocated —" into stored data elsewhere in this
 * catalogue. The server validates every selection again anyway.
 */
(function () {
  "use strict";

  var state = null;
  var comparison = null;
  var currentList = "";
  var editingSupplier = "";

  /* ---------------------------------------------------------------- utils */

  function $(id) { return document.getElementById(id); }

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }

  // option always carries an explicit value — see the note at the top.
  function option(value, label, selected) {
    var node = document.createElement("option");
    node.value = value;
    node.textContent = label;
    if (selected) node.selected = true;
    return node;
  }

  function fill(select, options, selectedValue) {
    clear(select);
    options.forEach(function (each) {
      select.appendChild(option(each.value, each.label, each.value === selectedValue));
    });
  }

  function flash(message, level) {
    var node = $("flash");
    node.textContent = message;
    node.setAttribute("data-level", level || "ok");
    node.hidden = !message;
    if (message) window.setTimeout(function () { node.hidden = true; }, 9000);
  }

  function api(method, path, body) {
    var init = { method: method, headers: { "Accept": "application/json" } };
    if (body !== undefined) {
      init.headers["Content-Type"] = "application/json";
      init.body = JSON.stringify(body);
    }
    return fetch(path, init).then(function (response) {
      return response.json().catch(function () { return {}; }).then(function (payload) {
        if (!response.ok) throw new Error(payload.error || ("request failed: " + response.status));
        return payload;
      });
    });
  }

  function symbol() {
    var code = state && state.basis ? state.basis.currency : "INR";
    return code === "PHP" ? "₱" : "₹";
  }

  function amount(value) { return symbol() + value; }

  // Units here are the owner's own words, so this is deliberately crude: an
  // "s" unless the word already ends in one. The Go side does the same.
  function plural(unit, quantity) {
    if (!unit || Number(quantity) === 1 || /s$/.test(unit)) return unit;
    return unit + "s";
  }

  // numberOrBlank reads a form field that is allowed to be empty, so that "no
  // figure given" stays distinguishable from "nought".
  function numberOrBlank(id) {
    var raw = $(id).value.trim();
    return raw === "" ? null : raw;
  }

  function bps(id) {
    var raw = numberOrBlank(id);
    if (raw === null) return null;
    var parsed = Number(raw);
    if (!isFinite(parsed)) throw new Error("“" + raw + "” is not a percentage");
    return Math.round(parsed * 100);
  }

  function whole(id) {
    var raw = numberOrBlank(id);
    if (raw === null) return null;
    var parsed = Number(raw);
    if (!isFinite(parsed) || parsed < 0 || Math.floor(parsed) !== parsed) {
      throw new Error("“" + raw + "” is not a whole number of days");
    }
    return parsed;
  }

  /* ----------------------------------------------------------------- tabs */

  var panels = ["compare", "week", "prices", "suppliers", "items", "settings"];

  function showTab(name) {
    panels.forEach(function (each) { $("panel-" + each).hidden = each !== name; });
    Array.prototype.forEach.call(document.querySelectorAll(".tabs button"), function (button) {
      button.setAttribute("aria-pressed", button.getAttribute("data-tab") === name ? "true" : "false");
    });
  }

  /* -------------------------------------------------------------- loading */

  function load() {
    return api("GET", "/api/state").then(function (payload) {
      state = payload;
      $("data-file").textContent = payload.dataFile;
      $("set-data-file").textContent = payload.dataFile;
      renderPickers();
      renderSuppliers();
      renderItems();
      renderPriceGrid();
      renderWeek();
      renderSettings();
      return refreshComparison();
    }).catch(function (err) { flash(err.message, "bad"); });
  }

  function refreshComparison() {
    if (!currentList) {
      comparison = null;
      renderComparison();
      return Promise.resolve();
    }
    var query = "/api/compare?list=" + encodeURIComponent(currentList) +
      "&taxMode=" + encodeURIComponent($("tax-mode").value) +
      "&deliveryMode=" + encodeURIComponent($("delivery-mode").value);
    if ($("asof").value) query += "&asOf=" + encodeURIComponent($("asof").value);
    return api("GET", query).then(function (payload) {
      comparison = payload;
      renderComparison();
    }).catch(function (err) {
      comparison = null;
      renderComparison();
      flash(err.message, "bad");
    });
  }

  function renderPickers() {
    var lists = state.buyLists.map(function (list) {
      return { value: list.id, label: list.name + " · week of " + list.weekOf };
    });
    if (!lists.length) lists = [{ value: "", label: "— no buy-list yet —" }];
    if (!currentList || !state.buyLists.some(function (l) { return l.id === currentList; })) {
      currentList = state.buyLists.length ? state.buyLists[0].id : "";
    }
    fill($("buylist"), lists, currentList);
    if (!$("asof").value) $("asof").value = state.today;

    var items = state.skus.map(function (sku) {
      return { value: sku.code, label: sku.code + " · " + sku.name + " (per " + sku.unit + ")" };
    });
    fill($("week-add-item"), [{ value: "", label: "— choose an item —" }].concat(items), "");
    fill($("price-item"), [{ value: "", label: "— choose an item —" }].concat(items), "");

    var suppliers = state.suppliers.map(function (s) { return { value: s.id, label: s.name }; });
    if (!editingSupplier || !state.suppliers.some(function (s) { return s.id === editingSupplier; })) {
      editingSupplier = state.suppliers.length ? state.suppliers[0].id : "";
    }
    fill($("price-supplier"), suppliers.length ? suppliers
      : [{ value: "", label: "— no suppliers on the book —" }], editingSupplier);

    fill($("sup-kind"), state.supplierKinds.map(function (kind) {
      return { value: kind, label: kind };
    }), "local distributor");
    fill($("sup-carriage"), state.carriageBases.map(function (basis) {
      return { value: basis.value, label: basis.label };
    }), "charged");
    var currencies = state.currencies.map(function (code) { return { value: code, label: code }; });
    fill($("sup-currency"), currencies, state.basis.currency);
    fill($("set-currency"), currencies, state.basis.currency);
    $("price-currency").textContent = "in " + state.basis.currency;
  }

  /* ---------------------------------------------------------- comparison */

  function renderComparison() {
    var basisLine = $("basis-line"), creditNote = $("credit-note");
    var warnings = $("warnings"), awards = $("awards"), contrast = $("contrast");
    var matrix = $("matrix"), excluded = $("excluded"), noPrice = $("no-price");

    clear(warnings); clear(awards); clear(matrix); clear(excluded); clear(contrast);
    excluded.hidden = true; contrast.hidden = true; noPrice.hidden = true;

    if (!comparison) {
      basisLine.textContent = "No buy-list chosen, so there is nothing to compare.";
      creditNote.textContent = "Make a buy-list under “What we need” and this page fills in.";
      matrix.appendChild(el("caption", "empty", "Nothing to compare yet."));
      return;
    }

    basisLine.textContent = comparison.basisText;
    creditNote.textContent = comparison.creditNote;

    (comparison.warnings || []).forEach(function (line) {
      warnings.appendChild(el("li", null, line));
    });

    if (comparison.noPriceNote) {
      clear(noPrice);
      noPrice.appendChild(el("p", null, comparison.noPriceNote));
      noPrice.hidden = false;
    }

    renderAward(awards, comparison.split);
    renderAward(awards, comparison.single);

    if (comparison.contrast && comparison.contrast.have) {
      var c = comparison.contrast;
      contrast.appendChild(el("strong", null, c.text));
      if (c.carriageNote) contrast.appendChild(el("p", null, c.carriageNote));
      if (c.creditNote) contrast.appendChild(el("p", null, c.creditNote));
      contrast.hidden = false;
    }

    renderMatrix(matrix);

    if ((comparison.excluded || []).length) {
      excluded.appendChild(el("h3", null, "Not in the comparison — and NOT because they are dear"));
      comparison.excluded.forEach(function (one) {
        var row = el("div", "one");
        row.appendChild(el("strong", null, one.name + ": "));
        row.appendChild(document.createTextNode(one.reasons.join(" ")));
        excluded.appendChild(row);
      });
      excluded.hidden = false;
    }
  }

  function renderAward(host, award) {
    if (!award) return;
    var card = el("div", "award");
    var cheaper = comparison.contrast && comparison.contrast.have &&
      comparison.contrast.cheaper === award.shape;
    if (cheaper) card.className = "award cheaper";
    card.appendChild(el("h3", null, award.title));

    if (!award.possible) {
      card.appendChild(el("p", "impossible", award.why || "Not possible on this basis."));
      (award.notCovered || []).forEach(function (line) {
        card.appendChild(el("p", "totalline", line));
      });
      (award.blockers || []).forEach(function (line) {
        card.appendChild(el("p", "impossible", line));
      });
      host.appendChild(card);
      return;
    }

    card.appendChild(el("div", "total", amount(award.total)));
    var sub = "goods " + amount(award.goods) + " + carriage " + amount(award.carriage);
    card.appendChild(el("div", "totalline", sub));
    if (award.creditPriced) {
      card.appendChild(el("div", "totalline",
        "credit valued " + amount(award.creditAdj) + " → ranked on " + amount(award.ranked)));
    } else {
      card.appendChild(el("div", "totalline", "credit days NOT priced"));
    }
    card.appendChild(el("p", "who2", award.suppliers.join(", ")));

    if (!award.placeable) {
      card.appendChild(el("p", "impossible", "CANNOT BE PLACED AS IT STANDS"));
    }
    (award.blockers || []).forEach(function (line) {
      card.appendChild(el("p", "impossible", line));
    });

    var table = el("table");
    award.picks.forEach(function (pick) {
      var row = el("tr");
      var what = el("td");
      what.appendChild(document.createTextNode(pick.skuCode + " · " + pick.name));
      what.appendChild(el("span", "sub2",
        pick.supplierName + " · " + orderText(pick) + " · " + amount(pick.unitPrice) + " a " + pick.unit));
      if (pick.notCompared) what.appendChild(el("span", "sub2", pick.notCompared));
      if (Number(pick.overSupply) > 0) {
        what.appendChild(el("span", "sub2",
          "brings in " + pick.overSupply + " " + pick.unit + " more than the week needs — real stock, paid for"));
      }
      row.appendChild(what);
      row.appendChild(el("td", "num", amount(pick.lineCost)));
      table.appendChild(row);
    });
    card.appendChild(table);

    if ((award.notCovered || []).length) {
      card.appendChild(el("p", "impossible", "Still to be sourced:"));
      award.notCovered.forEach(function (line) { card.appendChild(el("p", "totalline", line)); });
    }
    if ((award.ties || []).length || (award.assumptions || []).length) {
      var list = el("ul");
      (award.ties || []).concat(award.assumptions || []).forEach(function (line) {
        list.appendChild(el("li", null, line));
      });
      card.appendChild(list);
    }
    host.appendChild(card);
  }

  function orderText(pick) {
    if (!pick.order || Number(pick.order.paid) === 0) return "nothing to order";
    var text = "order " + pick.order.paid + " " + pick.pricedUnit;
    if (Number(pick.order.free) > 0) {
      text += ", receive " + pick.order.received + " (" + pick.order.free + " free)";
    }
    return text;
  }

  function renderMatrix(table) {
    if (!comparison.suppliers.length) {
      table.appendChild(el("caption", "empty", "No suppliers on the book. Add one under “Suppliers”."));
      return;
    }
    var head = el("thead"), headRow = el("tr");
    headRow.appendChild(el("th", null, "Item"));
    comparison.suppliers.forEach(function (column) {
      var cell = el("th", "dealercol");
      cell.appendChild(document.createTextNode(column.name));
      cell.appendChild(el("span", "sub2", column.carriageText));
      cell.appendChild(el("span", "sub2", column.termsText));
      if (!column.comparable) {
        cell.appendChild(el("span", "label", "NOT COMPARABLE"));
        cell.appendChild(el("span", "sub2", "the reason is on every cell below, and under the table"));
      }
      headRow.appendChild(cell);
    });
    head.appendChild(headRow);
    table.appendChild(head);

    var body = el("tbody");
    comparison.lines.forEach(function (row) {
      var tr = el("tr");
      if (!row.haveBest) tr.className = "norow";
      var what = el("td");
      what.appendChild(document.createTextNode(row.skuCode));
      what.appendChild(el("span", "sub2", row.name + (row.spec ? " · " + row.spec : "")));
      what.appendChild(el("span", "sub2", "need " + row.needText));
      what.appendChild(el("span", "sub2", row.coverage));
      if (!row.haveBest) what.appendChild(el("span", "sub2", row.noPrice));
      else if (row.haveRunnerUp) {
        what.appendChild(el("span", "sub2",
          "next: " + row.runnerUp + ", " + amount(row.runnerUpGap) + " a " + row.unit + " dearer"));
      }
      tr.appendChild(what);

      row.cells.forEach(function (cell) {
        tr.appendChild(renderCell(cell, row));
      });
      body.appendChild(tr);
    });
    table.appendChild(body);

    var foot = el("tfoot");
    [["Goods", "goods"], ["Carriage", "carriage"], ["Total", "total"]].forEach(function (pair) {
      var tr = el("tr");
      tr.appendChild(el("th", null, pair[0]));
      comparison.suppliers.forEach(function (column) {
        var cell = el("td", "num");
        if (!column.haveTotal) {
          cell.appendChild(el("span", "label", "no total"));
        } else {
          cell.appendChild(el("span", "amount", amount(column[pair[1]])));
        }
        tr.appendChild(cell);
      });
      foot.appendChild(tr);
    });
    var creditRow = el("tr");
    creditRow.appendChild(el("th", null, comparison.basis.financeBps > 0 ? "Credit valued" : "Credit days"));
    comparison.suppliers.forEach(function (column) {
      var cell = el("td", "num");
      if (comparison.basis.financeBps > 0) {
        cell.appendChild(el("span", "amount", column.haveTotal ? amount(column.creditAdj) : "—"));
      } else {
        cell.appendChild(el("span", "amount",
          column.haveCreditDays ? column.creditDays + " days" : "not stated"));
        cell.appendChild(el("span", "sub2", "not priced"));
      }
      appendCaveat(cell, column);
      creditRow.appendChild(cell);
    });
    foot.appendChild(creditRow);
    table.appendChild(foot);
  }

  function appendCaveat(cell, column) {
    if (column.totalCaveat) cell.appendChild(el("span", "sub2", column.totalCaveat));
  }

  function renderCell(cell, row) {
    var td = el("td", "cell " + cell.status + (cell.best ? " best" : ""));
    if (cell.status === "priced") {
      td.appendChild(el("span", "amount", amount(cell.unitPrice) + " / " + row.unit));
      td.appendChild(el("span", "sub2", "line " + amount(cell.lineCost)));
      if (cell.order && Number(cell.order.free) > 0) {
        td.appendChild(el("span", "sub2",
          "order " + cell.order.paid + " " + cell.pricedUnit + " → " + cell.order.received + " free-goods in"));
      }
      if (cell.stale) td.appendChild(el("span", "assume", cell.age + " days old"));
      var details = el("details", "assumptions");
      details.appendChild(el("summary", null, "how"));
      var list = el("ul");
      (cell.derivation || []).forEach(function (line) { list.appendChild(el("li", null, line)); });
      details.appendChild(list);
      td.appendChild(details);
      return td;
    }
    td.className = "cell gap " + cell.status;
    td.appendChild(el("span", "label", cell.status === "notQuoted" ? "not quoted" : "not comparable"));
    td.appendChild(el("span", "sub2", cell.reason));
    return td;
  }

  /* --------------------------------------------------------------- week */

  function renderWeek() {
    var table = $("week-lines");
    clear(table);
    var list = currentListObject();
    if (!list) {
      $("week-name").value = "";
      table.appendChild(el("caption", "empty", "No buy-list yet. Name one and press “New buy-list”."));
      return;
    }
    $("week-name").value = list.name;
    $("week-date").value = list.weekOf;

    var head = el("thead"), headRow = el("tr");
    ["Item", "Need", "Unit", "Note", ""].forEach(function (label) {
      headRow.appendChild(el("th", label === "Need" ? "num" : null, label));
    });
    head.appendChild(headRow);
    table.appendChild(head);

    var body = el("tbody");
    if (!list.lines.length) {
      var empty = el("tr");
      var cell = el("td", "empty", "Nothing on this list yet — and an empty list is not “nothing to buy”.");
      cell.colSpan = 5;
      empty.appendChild(cell);
      body.appendChild(empty);
    }
    list.lines.forEach(function (line) {
      var sku = skuOf(line.skuCode) || { name: line.skuCode, unit: "" };
      var tr = el("tr");
      var what = el("td");
      what.appendChild(document.createTextNode(line.skuCode));
      what.appendChild(el("span", "sub2", sku.name));
      tr.appendChild(what);
      tr.appendChild(el("td", "num", line.need));
      tr.appendChild(el("td", null, sku.unit));
      tr.appendChild(el("td", null, line.note || ""));
      var acts = el("td", "acts");
      var remove = el("button", "danger", "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () { removeWeekLine(line.skuCode); });
      acts.appendChild(remove);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
    table.appendChild(body);
  }

  function currentListObject() {
    if (!state) return null;
    for (var i = 0; i < state.buyLists.length; i++) {
      if (state.buyLists[i].id === currentList) return state.buyLists[i];
    }
    return null;
  }

  function skuOf(code) {
    for (var i = 0; i < state.skus.length; i++) {
      if (state.skus[i].code === code) return state.skus[i];
    }
    return null;
  }

  function saveList(list) {
    return api("PUT", "/api/buy-list", list).then(function (saved) {
      currentList = saved.id;
      return load();
    }).catch(function (err) { flash(err.message, "bad"); });
  }

  function removeWeekLine(code) {
    var list = currentListObject();
    if (!list) return;
    var copy = JSON.parse(JSON.stringify(list));
    copy.lines = copy.lines.filter(function (line) { return line.skuCode !== code; });
    saveList(copy);
  }

  /* --------------------------------------------------------- price book */

  function renderPriceGrid() {
    var table = $("price-grid");
    clear(table);
    var supplier = supplierOf(editingSupplier);
    if (!supplier) {
      $("price-terms").textContent = "No supplier chosen.";
      table.appendChild(el("caption", "empty", "Add a supplier first."));
      return;
    }
    $("price-terms").textContent = supplier.name + " · prices in " + supplier.terms.currency +
      " · " + carriageLabel(supplier);

    var head = el("thead"), headRow = el("tr");
    ["Item", "Price", "Per", "Pack", "Tax", "Scheme", "Taken down", ""].forEach(function (label) {
      headRow.appendChild(el("th", label === "Price" ? "num" : null, label));
    });
    head.appendChild(headRow);
    table.appendChild(head);

    var body = el("tbody");
    var mine = state.prices.filter(function (p) { return p.supplierId === supplier.id; });
    if (!mine.length) {
      var empty = el("tr");
      var cell = el("td", "empty", "No prices from this supplier yet. A supplier with no prices is not a cheap supplier — they simply are not in any comparison.");
      cell.colSpan = 8;
      empty.appendChild(cell);
      body.appendChild(empty);
    }
    mine.forEach(function (price) {
      var sku = skuOf(price.skuCode) || { name: price.skuCode, unit: "" };
      var tr = el("tr");
      var what = el("td");
      what.appendChild(document.createTextNode(price.skuCode));
      what.appendChild(el("span", "sub2", sku.name));
      tr.appendChild(what);
      tr.appendChild(el("td", "num", amount(price.price)));
      tr.appendChild(el("td", null, price.pricedUnit));
      tr.appendChild(el("td", "mono", Number(price.packUnits) > 0
        ? price.packUnits + " " + sku.unit : (price.pricedUnit === sku.unit ? "—" : "NOT STATED")));
      tr.appendChild(el("td", "mono", taxText(price)));
      tr.appendChild(el("td", "mono", schemeText(price, price.pricedUnit)));
      tr.appendChild(el("td", "mono", price.quotedOn || "not dated"));
      var acts = el("td", "acts");
      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { loadPriceForm(price); });
      acts.appendChild(edit);
      var remove = el("button", "danger", "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () {
        api("DELETE", "/api/price?supplier=" + encodeURIComponent(price.supplierId) +
          "&item=" + encodeURIComponent(price.skuCode))
          .then(load).catch(function (err) { flash(err.message, "bad"); });
      });
      acts.appendChild(remove);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
    table.appendChild(body);
  }

  function taxText(price) {
    if (price.taxMode === "notStated") return "NOT STATED";
    var words = price.taxMode === "inclusive" ? "inclusive" : "before tax";
    if (price.taxBps === -1) return words + ", rate NOT STATED";
    return words + " @ " + (price.taxBps / 100) + "%";
  }

  function schemeText(price, unit) {
    if (!price.scheme || Number(price.scheme.buy) === 0 || Number(price.scheme.free) === 0) return "—";
    var text = "buy " + price.scheme.buy + " get " + price.scheme.free + " free";
    if (Number(price.scheme.minQty) > 0) text += ", min " + price.scheme.minQty + " " + unit;
    return text;
  }

  function carriageLabel(supplier) {
    var terms = supplier.terms;
    switch (terms.carriage) {
      case "inPrice": return "delivered, carriage already in the rate";
      case "charged": return terms.haveCarriageFee
        ? "delivered, carriage " + symbol() + terms.carriageFee + " an order"
        : "delivered, charged separately — NO FIGURE GIVEN";
      case "collect": return terms.haveCarriageFee
        ? "you collect, trip costs " + symbol() + terms.carriageFee
        : "you collect — trip cost NOT STATED";
      default: return "carriage basis NOT STATED";
    }
  }

  function supplierOf(id) {
    for (var i = 0; i < state.suppliers.length; i++) {
      if (state.suppliers[i].id === id) return state.suppliers[i];
    }
    return null;
  }

  function loadPriceForm(price) {
    var sku = skuOf(price.skuCode) || { unit: "" };
    $("price-item").value = price.skuCode;
    $("price-amount").value = price.price;
    $("price-unit").value = price.pricedUnit;
    $("price-pack").value = Number(price.packUnits) > 0 ? price.packUnits : "";
    $("price-discount").value = price.discountBps ? price.discountBps / 100 : "";
    $("price-tax-mode").value = price.taxMode;
    $("price-tax-rate").value = price.taxBps === -1 ? "" : price.taxBps / 100;
    $("price-quoted-on").value = price.quotedOn || "";
    $("price-note").value = price.note || "";
    $("scheme-buy").value = Number(price.scheme.buy) > 0 ? price.scheme.buy : "";
    $("scheme-free").value = Number(price.scheme.free) > 0 ? price.scheme.free : "";
    $("scheme-min").value = Number(price.scheme.minQty) > 0 ? price.scheme.minQty : "";
    $("price-pack-unit").textContent = sku.unit ? "how many " + sku.unit + " in one" : "";
    schemePreview();
    showTab("prices");
  }

  function clearPriceForm() {
    ["price-amount", "price-unit", "price-pack", "price-discount", "price-tax-rate",
      "price-note", "scheme-buy", "scheme-free", "scheme-min"].forEach(function (id) { $(id).value = ""; });
    $("price-item").value = "";
    $("price-tax-mode").value = "notStated";
    $("price-quoted-on").value = state ? state.today : "";
    schemePreview();
  }

  // schemePreview spells the scheme back in words before it is saved, because
  // "buy 10 get 1 free" and "buy 10, the 10th free" are different offers.
  function schemePreview() {
    var buy = Number($("scheme-buy").value || 0);
    var free = Number($("scheme-free").value || 0);
    var min = Number($("scheme-min").value || 0);
    var unit = $("price-unit").value.trim() || "unit";
    if (!buy || !free) {
      $("scheme-preview").textContent = "No scheme on this price. Half a scheme — a buy quantity with no free quantity — is treated as none.";
      return;
    }
    var text = "Pay for " + buy + " " + unit + ", receive " + (buy + free) +
      ". An order of " + buy + " earns " + free + " free; the part of an order that does not fill another " +
      buy + " earns nothing.";
    if (min) text += " Orders under " + min + " " + unit + " earn NOTHING at all — not a share of it.";
    $("scheme-preview").textContent = text;
  }

  /* ---------------------------------------------------------- suppliers */

  function renderSuppliers() {
    var table = $("supplier-table");
    clear(table);
    var head = el("thead"), headRow = el("tr");
    ["Supplier", "Carriage", "Credit", "Minimum order", "Prices on the book", ""].forEach(function (label) {
      headRow.appendChild(el("th", null, label));
    });
    head.appendChild(headRow);
    table.appendChild(head);

    var body = el("tbody");
    if (!state.suppliers.length) {
      var empty = el("tr");
      var cell = el("td", "empty", "No suppliers yet. Add the two or three you actually buy from.");
      cell.colSpan = 6;
      empty.appendChild(cell);
      body.appendChild(empty);
    }
    state.suppliers.forEach(function (supplier) {
      var tr = el("tr");
      var who = el("td");
      who.appendChild(document.createTextNode(supplier.name));
      who.appendChild(el("span", "sub2", supplier.kind + (supplier.place ? " · " + supplier.place : "")));
      tr.appendChild(who);
      tr.appendChild(el("td", "mono", carriageLabel(supplier)));
      tr.appendChild(el("td", "mono", supplier.terms.haveCreditDays
        ? (supplier.terms.creditDays === 0 ? "cash on delivery" : supplier.terms.creditDays + " days")
        : "not stated"));
      tr.appendChild(el("td", "mono", supplier.terms.haveMinOrder
        ? symbol() + supplier.terms.minOrder : "none"));
      var count = state.prices.filter(function (p) { return p.supplierId === supplier.id; }).length;
      tr.appendChild(el("td", "mono", count + " of " + state.skus.length));
      var acts = el("td", "acts");
      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { loadSupplierForm(supplier); });
      acts.appendChild(edit);
      var remove = el("button", "danger", "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () {
        if (!window.confirm("Remove " + supplier.name + " and all " + count + " of their prices?")) return;
        api("DELETE", "/api/supplier?id=" + encodeURIComponent(supplier.id))
          .then(load).catch(function (err) { flash(err.message, "bad"); });
      });
      acts.appendChild(remove);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
    table.appendChild(body);
  }

  var supplierFormID = "";

  function loadSupplierForm(supplier) {
    supplierFormID = supplier.id;
    $("sup-name").value = supplier.name;
    $("sup-kind").value = supplier.kind;
    $("sup-place").value = supplier.place || "";
    $("sup-currency").value = supplier.terms.currency;
    $("sup-carriage").value = supplier.terms.carriage;
    $("sup-carriage-fee").value = supplier.terms.haveCarriageFee ? supplier.terms.carriageFee : "";
    $("sup-free-above").value = supplier.terms.haveFreeAbove ? supplier.terms.freeAbove : "";
    $("sup-credit").value = supplier.terms.haveCreditDays ? supplier.terms.creditDays : "";
    $("sup-min-order").value = supplier.terms.haveMinOrder ? supplier.terms.minOrder : "";
    carriageHint();
    showTab("suppliers");
  }

  function clearSupplierForm() {
    supplierFormID = "";
    ["sup-name", "sup-place", "sup-carriage-fee", "sup-free-above", "sup-credit", "sup-min-order"]
      .forEach(function (id) { $(id).value = ""; });
    carriageHint();
  }

  function carriageHint() {
    var hint = $("sup-carriage-hint");
    switch ($("sup-carriage").value) {
      case "charged": hint.textContent = "what they charge, per order"; break;
      case "collect": hint.textContent = "what the trip costs you, per order"; break;
      case "inPrice": hint.textContent = "nothing to enter — it is in the rate"; break;
      default: hint.textContent = "nothing to enter until the basis is known";
    }
  }

  /* -------------------------------------------------------------- items */

  function renderItems() {
    var table = $("item-table");
    clear(table);
    var head = el("thead"), headRow = el("tr");
    ["Code", "Name", "You count it in", "Priced by", ""].forEach(function (label) {
      headRow.appendChild(el("th", null, label));
    });
    head.appendChild(headRow);
    table.appendChild(head);

    var body = el("tbody");
    if (!state.skus.length) {
      var empty = el("tr");
      var cell = el("td", "empty", "No items yet. Start with the ten staples you buy every week.");
      cell.colSpan = 5;
      empty.appendChild(cell);
      body.appendChild(empty);
    }
    state.skus.forEach(function (sku) {
      var tr = el("tr");
      tr.appendChild(el("td", "mono", sku.code));
      var name = el("td");
      name.appendChild(document.createTextNode(sku.name));
      if (sku.spec) name.appendChild(el("span", "sub2", sku.spec));
      tr.appendChild(name);
      tr.appendChild(el("td", null, sku.unit));
      var count = state.prices.filter(function (p) { return p.skuCode === sku.code; }).length;
      tr.appendChild(el("td", "mono", count + " of " + state.suppliers.length + " suppliers"));
      var acts = el("td", "acts");
      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () {
        $("item-code").value = sku.code;
        $("item-name").value = sku.name;
        $("item-unit").value = sku.unit;
        $("item-spec").value = sku.spec || "";
        $("item-note").value = sku.notes || "";
      });
      acts.appendChild(edit);
      var remove = el("button", "danger", "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () {
        if (!window.confirm("Remove " + sku.code + " and its " + count + " prices?")) return;
        api("DELETE", "/api/item?code=" + encodeURIComponent(sku.code))
          .then(load).catch(function (err) { flash(err.message, "bad"); });
      });
      acts.appendChild(remove);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
    table.appendChild(body);
  }

  /* ----------------------------------------------------------- settings */

  function renderSettings() {
    $("set-tax").value = state.basis.taxMode;
    $("set-delivery").value = state.basis.deliveryMode;
    $("set-finance").value = state.basis.financeBps ? state.basis.financeBps / 100 : "";
    $("set-credit-ref").value = state.basis.creditRefDays || "";
    $("set-stale").value = state.basis.staleDays || "";
    $("set-shop").value = state.shop.name || "";
    $("set-place").value = state.shop.place || "";
    $("tax-mode").value = state.basis.taxMode;
    $("delivery-mode").value = state.basis.deliveryMode;
  }

  /* --------------------------------------------------------------- wire */

  function wire() {
    Array.prototype.forEach.call(document.querySelectorAll(".tabs button"), function (button) {
      button.addEventListener("click", function () { showTab(button.getAttribute("data-tab")); });
    });

    $("buylist").addEventListener("change", function () {
      currentList = $("buylist").value;
      renderWeek();
      refreshComparison();
    });
    ["asof", "tax-mode", "delivery-mode"].forEach(function (id) {
      $(id).addEventListener("change", refreshComparison);
    });

    $("export-split").addEventListener("click", function () { exportList("split"); });
    $("export-single").addEventListener("click", function () { exportList("single"); });

    $("week-new").addEventListener("click", function () {
      var name = $("week-name").value.trim();
      if (!name) { flash("Give the buy-list a name — the week will do.", "warn"); return; }
      saveList({ name: name, weekOf: $("week-date").value || state.today, lines: [] });
    });
    $("week-copy").addEventListener("click", function () {
      var list = currentListObject();
      if (!list) { flash("There is no list to copy.", "warn"); return; }
      saveList({
        name: $("week-name").value.trim() || ("Copy of " + list.name),
        weekOf: $("week-date").value || state.today,
        lines: JSON.parse(JSON.stringify(list.lines))
      });
    });
    $("week-add").addEventListener("click", function () {
      var list = currentListObject();
      if (!list) { flash("Make a buy-list first.", "warn"); return; }
      var code = $("week-add-item").value;
      var need = $("week-add-need").value.trim();
      if (!code) { flash("Choose an item.", "warn"); return; }
      if (!need) { flash("How many do you need?", "warn"); return; }
      var copy = JSON.parse(JSON.stringify(list));
      copy.lines = copy.lines.filter(function (line) { return line.skuCode !== code; });
      copy.lines.push({ skuCode: code, need: need, note: "" });
      $("week-add-need").value = "";
      saveList(copy);
    });
    $("week-add-item").addEventListener("change", function () {
      var sku = skuOf($("week-add-item").value);
      $("week-add-unit").textContent = sku ? "in " + sku.unit : "";
    });
    $("week-delete").addEventListener("click", function () {
      var list = currentListObject();
      if (!list) return;
      if (!window.confirm("Delete the buy-list “" + list.name + "”?")) return;
      api("DELETE", "/api/buy-list?id=" + encodeURIComponent(list.id)).then(function () {
        currentList = "";
        return load();
      }).catch(function (err) { flash(err.message, "bad"); });
    });

    $("price-supplier").addEventListener("change", function () {
      editingSupplier = $("price-supplier").value;
      renderPriceGrid();
    });
    $("price-item").addEventListener("change", function () {
      var sku = skuOf($("price-item").value);
      $("price-pack-unit").textContent = sku ? "how many " + sku.unit + " in one" : "leave blank if the same unit";
      if (sku && !$("price-unit").value.trim()) $("price-unit").value = sku.unit;
      schemePreview();
    });
    ["scheme-buy", "scheme-free", "scheme-min", "price-unit"].forEach(function (id) {
      $(id).addEventListener("input", schemePreview);
    });
    $("price-clear").addEventListener("click", clearPriceForm);
    $("price-save").addEventListener("click", savePrice);

    $("sup-carriage").addEventListener("change", carriageHint);
    $("sup-clear").addEventListener("click", clearSupplierForm);
    $("sup-save").addEventListener("click", saveSupplier);

    $("item-clear").addEventListener("click", function () {
      ["item-code", "item-name", "item-unit", "item-spec", "item-note"]
        .forEach(function (id) { $(id).value = ""; });
    });
    $("item-save").addEventListener("click", saveItem);
    $("set-save").addEventListener("click", saveSettings);
  }

  function exportList(shape) {
    if (!currentList) { flash("Choose a buy-list first.", "warn"); return; }
    var query = "/api/buy-list.csv?list=" + encodeURIComponent(currentList) +
      "&shape=" + encodeURIComponent(shape) +
      "&taxMode=" + encodeURIComponent($("tax-mode").value) +
      "&deliveryMode=" + encodeURIComponent($("delivery-mode").value);
    if ($("asof").value) query += "&asOf=" + encodeURIComponent($("asof").value);
    window.location.href = query;
  }

  function savePrice() {
    try {
      var code = $("price-item").value;
      if (!code) { flash("Choose an item.", "warn"); return; }
      if (!editingSupplier) { flash("Choose a supplier.", "warn"); return; }
      var taxMode = $("price-tax-mode").value;
      var rate = bps("price-tax-rate");
      var payload = {
        supplierId: editingSupplier,
        skuCode: code,
        price: $("price-amount").value.trim(),
        pricedUnit: $("price-unit").value.trim(),
        packUnits: numberOrBlank("price-pack") || "0",
        taxMode: taxMode,
        taxBps: taxMode === "notStated" || rate === null ? -1 : rate,
        discountBps: bps("price-discount") || 0,
        scheme: {
          buy: numberOrBlank("scheme-buy") || "0",
          free: numberOrBlank("scheme-free") || "0",
          minQty: numberOrBlank("scheme-min") || "0",
          note: ""
        },
        quotedOn: $("price-quoted-on").value || "",
        note: $("price-note").value.trim()
      };
      api("PUT", "/api/price", payload).then(function () {
        flash("Price saved.", "ok");
        clearPriceForm();
        return load();
      }).catch(function (err) { flash(err.message, "bad"); });
    } catch (err) { flash(err.message, "bad"); }
  }

  function saveSupplier() {
    try {
      var carriage = $("sup-carriage").value;
      var fee = numberOrBlank("sup-carriage-fee");
      var freeAbove = numberOrBlank("sup-free-above");
      var credit = whole("sup-credit");
      var minOrder = numberOrBlank("sup-min-order");
      var payload = {
        id: supplierFormID,
        name: $("sup-name").value.trim(),
        kind: $("sup-kind").value,
        phone: "",
        place: $("sup-place").value.trim(),
        notes: "",
        terms: {
          currency: $("sup-currency").value,
          carriage: carriage,
          carriageFee: fee || "0",
          haveCarriageFee: fee !== null,
          freeAbove: freeAbove || "0",
          haveFreeAbove: freeAbove !== null,
          creditDays: credit === null ? 0 : credit,
          haveCreditDays: credit !== null,
          minOrder: minOrder || "0",
          haveMinOrder: minOrder !== null
        }
      };
      api("PUT", "/api/supplier", payload).then(function () {
        flash("Supplier saved.", "ok");
        clearSupplierForm();
        return load();
      }).catch(function (err) { flash(err.message, "bad"); });
    } catch (err) { flash(err.message, "bad"); }
  }

  function saveItem() {
    api("PUT", "/api/item", {
      code: $("item-code").value.trim(),
      name: $("item-name").value.trim(),
      spec: $("item-spec").value.trim(),
      unit: $("item-unit").value.trim(),
      notes: $("item-note").value.trim()
    }).then(function (payload) {
      flash(payload.warning || "Item saved.", payload.warning ? "warn" : "ok");
      return load();
    }).catch(function (err) { flash(err.message, "bad"); });
  }

  function saveSettings() {
    try {
      api("PUT", "/api/settings", {
        shop: {
          name: $("set-shop").value.trim(),
          place: $("set-place").value.trim(),
          note: ""
        },
        basis: {
          currency: $("set-currency").value,
          taxMode: $("set-tax").value,
          deliveryMode: $("set-delivery").value,
          asOf: state.basis.asOf,
          financeBps: bps("set-finance") || 0,
          creditRefDays: whole("set-credit-ref") || 0,
          staleDays: whole("set-stale") || 30
        }
      }).then(function () {
        flash("Settings saved.", "ok");
        return load();
      }).catch(function (err) { flash(err.message, "bad"); });
    } catch (err) { flash(err.message, "bad"); }
  }

  wire();
  clearPriceForm();
  load();
})();
