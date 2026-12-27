/* Draws the live Raft cluster in the hero.
 *
 * Time runs left to right. Each server is a horizontal line, each message a
 * stroke from its sender to its receiver, and the background takes a new
 * colour whenever a new leader is elected. The servers are Go code from
 * github.com/yuvi1-1/raftkv compiled to WebAssembly (see /demo). Until that
 * has loaded, the page shows raft/opening.json, a recording of the same run.
 */
(() => {
  const $ = (id) => document.getElementById(id);
  const canvas = $('trace'), hero = canvas.parentElement, list = $('servers');
  const ctx = canvas.getContext('2d');
  const COLOURS = ['#ff9c85', '#c3b1ff', '#8cc8ff', '#ffc53d', '#7ed9a8'];
  const INK = '#10151c', NOBODY = '#d9dee3';
  const colour = (term) => (term ? COLOURS[term % COLOURS.length] : NOBODY);
  const still = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const ROLE = { follower: 'follower', 'pre-candidate': 'wants a vote', candidate: 'wants a vote', leader: 'leader', down: 'crashed' };

  let now = 0, wasm = null, playing = !still, visible = true;
  let bands, lanes, msgs, byId, acks, leader;

  function clear() {
    bands = [{ t: -1e9, term: 0 }];
    lanes = Array.from({ length: 5 }, () => [{ t: -1e9, role: 'follower' }]);
    msgs = []; byId = new Map(); acks = []; leader = null;
  }

  const last = (a) => a[a.length - 1];

  function take(events) {
    for (const [kind, t, node, to, at, msg, id, role, term] of events) {
      const lane = lanes[node - 1];
      if (kind === 'send') {
        const m = { a: node - 1, b: to - 1, t, at, msg, lost: false };
        msgs.push(m); byId.set(id, m);
      } else if (kind === 'lost') {
        const m = byId.get(id); if (m) m.lost = true;
      } else if (kind === 'ack') {
        acks.push({ t, n: node - 1 });
      } else {
        const r = kind === 'crash' ? 'down' : kind === 'start' ? 'follower' : role;
        lane.push({ t, role: r });
        if (r === 'leader') {
          if (!leader || term >= leader.term) { leader = { node, term }; bands.push({ t, term, node }); }
        } else if (leader && leader.node === node) {
          leader = null; bands.push({ t, term: 0 });
        }
      }
    }
  }

  function forget(before) {
    while (msgs.length && msgs[0].at < before) msgs.shift();
    while (acks.length && acks[0].t < before) acks.shift();
    while (bands.length > 1 && bands[1].t < before) bands.shift();
    for (const l of lanes) while (l.length > 1 && l[1].t < before) l.shift();
    if (byId.size > 4000) for (const [k, m] of byId) if (m.at < before) byId.delete(k);
  }

  /* ---- drawing ---- */

  let W, H, plot, ys, perMs, left;
  function measure() {
    const r = hero.getBoundingClientRect(), dpr = Math.min(devicePixelRatio || 1, 2);
    W = r.width; H = r.height;
    canvas.width = Math.round(W * dpr); canvas.height = Math.round(H * dpr);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ys = [...list.children].map((li) => { const b = li.getBoundingClientRect(); return b.top - r.top + b.height / 2; });
    plot = W - list.offsetWidth;
    perMs = plot / Math.min(20000, Math.max(8500, plot / 0.055));
    left = parseFloat(getComputedStyle(document.querySelector('.bar')).paddingLeft) + document.querySelector('.bar').getBoundingClientRect().left;
  }
  const X = (t) => plot - (now - t) * perMs;

  function draw() {
    // one colour band per leader, grey while there is none
    bands.forEach((b, i) => {
      const x0 = Math.max(0, X(b.t)), x1 = i + 1 < bands.length ? X(bands[i + 1].t) : W;
      if (x1 <= 0) return;
      ctx.fillStyle = colour(b.term);
      ctx.fillRect(x0, 0, Math.ceil(x1 - x0) + 1, H);
    });

    // band names, kept on screen while their band is
    ctx.fillStyle = INK; ctx.font = '600 15px Anek, system-ui, sans-serif'; ctx.textBaseline = 'alphabetic';
    bands.forEach((b, i) => {
      const x0 = Math.max(X(b.t) + 10, left), x1 = i + 1 < bands.length ? X(bands[i + 1].t) : plot;
      const s = b.term ? `Server ${b.node} leads` : 'No leader';
      if (x1 - x0 > ctx.measureText(s).width + 8) ctx.fillText(s, x0, ys[0] - 30);
    });

    // messages
    ctx.lineCap = 'butt'; ctx.strokeStyle = INK;
    for (const m of msgs) {
      const x0 = X(m.t), y0 = ys[m.a], f = Math.min(1, (now - m.t) / (m.at - m.t));
      if (X(m.at) < 0) continue;
      const strong = m.msg === 'vote' || m.msg === 'ballot';
      ctx.globalAlpha = strong ? 0.95 : m.msg === 'append' ? 0.6 : 0.2;
      if (m.lost) ctx.globalAlpha *= 0.45;
      ctx.lineWidth = strong ? 1.8 : m.msg === 'append' ? 1.6 : 1;
      ctx.beginPath(); ctx.moveTo(x0, y0);
      ctx.lineTo(x0 + (X(m.at) - x0) * f, y0 + (ys[m.b] - y0) * f); ctx.stroke();
    }
    ctx.globalAlpha = 1;

    // servers
    lanes.forEach((l, n) => l.forEach((s, i) => {
      const x0 = Math.max(0, X(s.t)), x1 = i + 1 < l.length ? X(l[i + 1].t) : plot, y = ys[n];
      if (x1 < 0) return;
      if (s.role === 'down') { // a cross where it crashed, then nothing
        const x = X(s.t); ctx.lineWidth = 3.5;
        if (x > 0) { ctx.beginPath(); ctx.moveTo(x - 7, y - 7); ctx.lineTo(x + 7, y + 7); ctx.moveTo(x + 7, y - 7); ctx.lineTo(x - 7, y + 7); ctx.stroke(); }
        return;
      }
      ctx.lineWidth = s.role === 'leader' ? 11 : s.role === 'follower' ? 2 : 5;
      ctx.beginPath(); ctx.moveTo(x0, y); ctx.lineTo(x1, y); ctx.stroke();
    }));

    // confirmed writes, punched out of the leader's line
    ctx.fillStyle = '#fff';
    for (const a of acks) { const x = X(a.t); if (x > 0) ctx.fillRect(x - 5, ys[a.n] - 2.5, 5, 5); }

    // now
    ctx.lineWidth = 2; ctx.beginPath(); ctx.moveTo(plot, ys[0] - 23); ctx.lineTo(plot, ys[4] + 23); ctx.stroke();
  }

  /* ---- words and controls ---- */

  const rows = [1, 2, 3, 4, 5].map((id) => {
    const li = document.createElement('li');
    li.innerHTML = `<div><b>Server ${id}</b><span></span></div><button type="button" hidden></button>`;
    list.append(li);
    const btn = li.querySelector('button');
    btn.addEventListener('click', () => act(last(lanes[id - 1]).role === 'down' ? 'restart' : 'crash', id));
    return { li, role: li.querySelector('span'), btn, was: '' };
  });

  let saidLeader = -1, saidUp = -1, saidCount = '';
  function words() {
    rows.forEach((r, i) => {
      const role = last(lanes[i]).role;
      if (role === r.was) return;
      r.was = role;
      r.li.className = role === 'leader' ? 'leader' : role === 'down' ? 'down' : '';
      r.role.textContent = ROLE[role];
      r.btn.textContent = role === 'down' ? 'Restart' : 'Crash';
      r.btn.setAttribute('aria-label', `${r.btn.textContent} server ${i + 1}`);
    });
    const up = lanes.filter((l) => last(l).role !== 'down').length, who = leader ? leader.node : 0;
    if (who !== saidLeader || up !== saidUp) {
      saidLeader = who; saidUp = up;
      $('status').textContent = who ? `Server ${who} leads.`
        : up < 3 ? `Only ${up} of 5 servers ${up === 1 ? 'is' : 'are'} up.` : 'No leader. The others are voting.';
      document.documentElement.style.setProperty('--term', colour(leader && leader.term));
      $('crash').disabled = !who;
    }
    if (wasm) {
      const s = wasm.status();
      const c = up < 3 ? 'Raft needs three to agree, so writes wait.' : `${s.acked} writes confirmed, ${s.lost || 'none'} lost.`;
      if (c !== saidCount) $('count').textContent = saidCount = c;
    }
  }

  function advance(ms) { take(wasm.advance(ms)); now += ms; forget(now - plot / perMs - 1000); }

  function act(what, id) {
    if (!wasm) return;
    wasm[what](id);
    advance(1);
    // Without motion, jump ahead to where the result can be seen.
    if (still && !playing) advance(5200);
    else if (!playing) setPlaying(true);
    words(); draw();
  }

  function setPlaying(p) { playing = p; $('play').textContent = p ? 'Pause' : 'Play'; prev = 0; if (p) requestAnimationFrame(frame); }

  let prev = 0, queued = false;
  function frame(t) {
    if (queued) return;
    if (!playing || !wasm || !visible || document.hidden) { prev = 0; return; }
    if (prev) { advance(Math.min(50, Math.round(t - prev))); words(); draw(); }
    prev = t;
    queued = true;
    requestAnimationFrame((u) => { queued = false; frame(u); });
  }
  const wake = () => { prev = 0; requestAnimationFrame(frame); };

  $('crash').addEventListener('click', () => leader && act('crash', leader.node));
  $('play').addEventListener('click', () => setPlaying(!playing));
  document.addEventListener('visibilitychange', wake);
  new IntersectionObserver(([e]) => { visible = e.isIntersecting; if (visible) wake(); }).observe(hero);
  new ResizeObserver(() => { measure(); if (bands) draw(); }).observe(hero);

  /* ---- loading ---- */

  async function goLive() {
    if (!('DecompressionStream' in window) || !window.WebAssembly) throw new Error('not supported');
    await new Promise((ok, no) => {
      const s = document.createElement('script'); s.src = 'raft/wasm_exec.js'; s.onload = ok; s.onerror = no; document.head.append(s);
    });
    const res = await fetch('raft/raft.wasm.gz');
    if (!res.ok) throw new Error('not found');
    const bytes = await new Response(res.body.pipeThrough(new DecompressionStream('gzip'))).arrayBuffer();
    const go = new Go();
    const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
    const ready = new Promise((ok) => addEventListener('raftready', ok, { once: true }));
    go.run(instance);
    await ready;
    wasm = window.raftDemo;
    clear(); take(wasm.open()); // the same run as the recording, now live
    rows.forEach((r) => { r.btn.hidden = false; });
    $('controls').hidden = false; $('play').textContent = playing ? 'Pause' : 'Play';
    measure(); words(); draw(); wake();
  }

  // If the live version can't run, say that this is the recording.
  const start = () => goLive().catch(() => {
    $('what').textContent = 'This is a recording of my Raft code electing a new leader after a crash. Each line is a server, each stroke between them is a message, and each colour is one leader.';
  });

  clear(); measure();
  fetch('raft/opening.json').then((r) => r.json()).then(async (o) => {
    now = o.now; take(o.events); words();
    if (document.fonts) await document.fonts.load('600 15px Anek').catch(() => {});
    measure(); draw();
    if (document.readyState === 'complete') start(); else addEventListener('load', start, { once: true });
  }).catch(() => {});

  /* ---- the reels further down ---- */
  const reels = $('reels'), films = [...document.querySelectorAll('.reels video')];
  reels.addEventListener('click', () => {
    const on = films[0].paused;
    films.forEach((v) => (on ? v.play() : v.pause()));
    reels.textContent = on ? 'Pause the videos' : 'Play the videos';
  });
})();
