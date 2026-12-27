/* TestPilot's audit of its example shopping cart. The data in audit.json is
 * the output of `testpilot audit examples/shopping_cart --tests-dir tests_baseline`. */
(async () => {
  const box = document.getElementById('audit'), verdict = document.getElementById('verdict');
  const data = await fetch('assets/audit.json').then((r) => r.json()).catch(() => null);
  if (!data) return;
  const el = (tag, text, cls) => { const e = document.createElement(tag); if (text) e.textContent = text; if (cls) e.className = cls; return e; };
  const rows = new Map(); let picked = null;

  for (const [n, full] of data.lines) {
    const src = full.trim(), row = el('div', '', 'row'), code = el('code', src), marks = el('div', '', 'marks');
    code.style.paddingLeft = `calc(${full.length - full.trimStart().length} * var(--indent))`;
    row.append(el('span', n, 'n'), code, marks); box.append(row);
    rows.set(n, { row, code, marks, src });
  }
  for (const c of data.changes) {
    const b = el('button', '', c.caught ? '' : 'missed'); b.type = 'button'; b.append(el('i'));
    b.setAttribute('aria-label', `Line ${c.line}: ${c.cut[1]} becomes ${c.cut[2]}, ${c.caught ? 'caught' : 'missed'}`);
    b.setAttribute('aria-pressed', 'false');
    b.addEventListener('click', () => pick(c, b));
    rows.get(c.line).marks.append(b); c.button = b;
  }
  function pick(c, b) {
    if (picked) { const p = rows.get(picked.line); p.code.textContent = p.src; p.row.classList.remove('on'); picked.button.setAttribute('aria-pressed', 'false'); }
    const r = rows.get(c.line), [a, was, is, z] = c.cut;
    r.code.replaceChildren(a, el('del', was), ' ', el('ins', is), z);
    r.row.classList.add('on'); b.setAttribute('aria-pressed', 'true'); picked = c;
    verdict.replaceChildren(el('strong', c.caught ? 'Caught. ' : 'Missed. '),
      c.caught ? 'At least one test failed, so someone would have noticed.' : `${c.say} All nine tests still passed.`);
  }
  const first = data.changes.find((c) => c.cut[1] === '0.18');
  pick(first, first.button);
})();
