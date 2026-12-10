package localbrowser

import "encoding/json"

// BuildOverlayJS generates the Shadow DOM blue cursor, ripple ring, and top-right status pill overlay script.
func BuildOverlayJS(label string, x, y float64, hasPoint bool, state string) string {
	payload, _ := json.Marshal(map[string]any{
		"label":    label,
		"x":        x,
		"y":        y,
		"hasPoint": hasPoint,
		"state":    state,
	})
	return `(function(cfg){
  try {
    const id = '__skymythos_browser_action_overlay__';
    let host = document.getElementById(id);
    const isNew = !host;
    if (!host) {
      host = document.createElement('div');
      host.id = id;
      host.setAttribute('aria-hidden', 'true');
      host.style.cssText = 'all:initial;position:fixed;inset:0;z-index:2147483647;pointer-events:none';
      const shadow = host.attachShadow({ mode: 'open' });
      const style = document.createElement('style');
      style.textContent = '.cursor,.ring,.status{position:fixed;pointer-events:none;box-sizing:border-box}.cursor{width:14px;height:14px;border-radius:50%;background:#2684ff;border:2px solid #fff;box-shadow:0 0 6px rgba(0,0,0,.4);transition:transform .16s ease}.ring{width:30px;height:30px;border:3px solid #2684ff;border-radius:50%;opacity:0}.ring.done{animation:smripple .55s ease-out}.status{top:12px;right:12px;border-radius:5px;background:#17304b;color:#fff;padding:6px 10px;font:12px sans-serif}.status.failed{background:#a32929}@keyframes smripple{from{transform:translate(-50%,-50%) scale(.4);opacity:1}to{transform:translate(-50%,-50%) scale(1.6);opacity:0}}';
      shadow.append(style);
      for (const cls of ['cursor', 'ring', 'status']) {
        const el = document.createElement('div'); el.className = cls; shadow.append(el);
      }
      document.documentElement.append(host);
    }
    clearTimeout(host._smTimer);
    const shadow = host.shadowRoot;
    const cursor = shadow.querySelector('.cursor');
    const ring = shadow.querySelector('.ring');
    const status = shadow.querySelector('.status');
    cursor.style.display = ring.style.display = cfg.hasPoint ? 'block' : 'none';
    if (cfg.hasPoint) {
      if (isNew) {
        cursor.style.transform = 'translate(' + (cfg.x - 24) + 'px,' + (cfg.y - 18) + 'px)';
        requestAnimationFrame(function(){ cursor.style.transform = 'translate(' + (cfg.x - 7) + 'px,' + (cfg.y - 7) + 'px)'; });
      } else {
        cursor.style.transform = 'translate(' + (cfg.x - 7) + 'px,' + (cfg.y - 7) + 'px)';
      }
      ring.style.left = cfg.x + 'px';
      ring.style.top = cfg.y + 'px';
    }
    ring.className = 'ring' + (cfg.state === 'done' ? ' done' : '');
    status.className = 'status' + (cfg.state === 'failed' ? ' failed' : '');
    status.textContent = cfg.label;
    host._smTimer = setTimeout(function(){ host.remove(); }, cfg.state === 'working' ? 12000 : 900);
  } catch (_) {}
})(` + string(payload) + `);`
}

// ObserveSnapshotJS collects visible interactive elements and stamps [sN:e1] ref attributes.
const ObserveSnapshotJS = `(function(){
  const maxLines = 180;
  const maxChars = 22000;
  window.__skymythos_snap_seq__ = (window.__skymythos_snap_seq__ || 0) + 1;
  const snapId = 's' + window.__skymythos_snap_seq__;
  window.__skymythos_current_snap__ = snapId;
  const isVisible = function(el) {
    if (!el || el.nodeType !== 1) return false;
    const style = window.getComputedStyle(el);
    if (!style || style.display === 'none' || style.visibility === 'hidden' || Number.parseFloat(style.opacity) === 0) return false;
    const rect = el.getBoundingClientRect();
    return rect.width >= 2 && rect.height >= 2;
  };
  const roleOf = function(el) {
    const ariaRole = (el.getAttribute('role') || '').trim();
    if (ariaRole) return ariaRole;
    const tag = el.tagName.toLowerCase();
    if (tag === 'a') return 'link';
    if (tag === 'button') return 'button';
    if (tag === 'select') return 'combobox';
    if (tag === 'textarea') return 'textbox';
    if (tag === 'input') {
      const t = (el.getAttribute('type') || 'text').toLowerCase();
      if (t === 'submit' || t === 'button' || t === 'reset') return 'button';
      if (t === 'checkbox') return 'checkbox';
      if (t === 'radio') return 'radio';
      return 'textbox';
    }
    return tag;
  };
  const labelOf = function(el) {
    const aria = (el.getAttribute('aria-label') || '').trim();
    if (aria) return aria;
    if (el.labels && el.labels.length > 0) {
      const lbl = Array.from(el.labels).map(function(l){ return (l.innerText || '').trim(); }).filter(Boolean).join(' ');
      if (lbl) return lbl;
    }
    const text = (el.innerText || el.textContent || '').replace(/\s+/g, ' ').trim();
    if (text) return text.slice(0, 80);
    return (el.getAttribute('placeholder') || el.getAttribute('title') || el.getAttribute('name') || '').trim().slice(0, 80);
  };
  const prev = document.querySelectorAll('[data-skymythos-ref],[data-skymythos-snap]');
  for (let i = 0; i < prev.length; i++) {
    prev[i].removeAttribute('data-skymythos-ref');
    prev[i].removeAttribute('data-skymythos-snap');
  }

  const selector = 'a[href],button,input:not([type="hidden"]),textarea,select,[role="button"],[role="link"],[role="textbox"],[role="combobox"],[role="checkbox"],[role="tab"],[tabindex]:not([tabindex="-1"])';
  const candidates = Array.from(document.querySelectorAll(selector));
  const lines = [];
  let idx = 0;
  for (const el of candidates) {
    if (!isVisible(el)) continue;
    if (el.disabled) continue;
    idx++;
    const ref = 'e' + idx;
    el.setAttribute('data-skymythos-snap', snapId);
    el.setAttribute('data-skymythos-ref', ref);
    const role = roleOf(el);
    const name = labelOf(el).replace(/"/g, "'");
    let extra = '';
    if ('value' in el && typeof el.value === 'string' && el.value && el.type !== 'password') {
      extra = ' value="' + el.value.slice(0, 60).replace(/"/g, "'") + '"';
    }
    lines.push('[' + snapId + ':' + ref + '] ' + role + (name ? ' "' + name + '"' : '') + extra);
    if (lines.length >= maxLines) break;
  }
  const heading = Array.from(document.querySelectorAll('h1,h2')).slice(0, 5).map(function(h){ return (h.innerText || '').trim(); }).filter(Boolean).join(' | ');
  let out = '';
  if (heading) out += 'Headings: ' + heading.slice(0, 240) + '\n';
  out += 'Snapshot: ' + snapId + '\nInteractive elements (' + lines.length + '):\n' + lines.join('\n');
  if (out.length > maxChars) out = out.slice(0, maxChars) + '\n... [truncated]';
  return { url: location.href, title: document.title || '', snapshotId: snapId, snapshot: out };
})()`

// BuildResolveTargetJS resolves an element by ref, CSS selector, or role+name and returns its viewport coordinates.
func BuildResolveTargetJS(ref, selector, role, name string) string {
	payload, _ := json.Marshal(map[string]string{
		"ref":      ref,
		"selector": selector,
		"role":     role,
		"name":     name,
	})
	return `(function(q){
  let el = null;
  if (q.ref) {
    const cleanRef = q.ref.replace(/^@/, '').trim();
    const currentSnap = window.__skymythos_current_snap__ || '';
    const colonIdx = cleanRef.indexOf(':');
    if (colonIdx !== -1) {
      const reqSnap = cleanRef.slice(0, colonIdx);
      const reqElem = cleanRef.slice(colonIdx + 1).replace(/"/g, '');
      if (currentSnap && reqSnap !== currentSnap) {
        return { found: false, stale: true, requestedSnap: reqSnap, currentSnap: currentSnap };
      }
      el = document.querySelector('[data-skymythos-snap="' + reqSnap.replace(/"/g, '') + '"][data-skymythos-ref="' + reqElem + '"]');
      if (!el && !currentSnap) {
        el = document.querySelector('[data-skymythos-ref="' + reqElem + '"]');
      }
    } else {
      const safeRef = cleanRef.replace(/"/g, '');
      el = currentSnap
        ? document.querySelector('[data-skymythos-snap="' + currentSnap + '"][data-skymythos-ref="' + safeRef + '"]')
        : document.querySelector('[data-skymythos-ref="' + safeRef + '"]');
    }
  } else if (q.selector) {
    el = document.querySelector(q.selector);
  } else if (q.name) {
    const all = Array.from(document.querySelectorAll('a,button,input,textarea,select,[role]'));
    el = all.find(function(item){
      const r = (item.getAttribute('role') || item.tagName.toLowerCase());
      const lbl = (item.getAttribute('aria-label') || item.innerText || item.getAttribute('placeholder') || '').replace(/\s+/g, ' ').trim();
      return (!q.role || r === q.role) && lbl === q.name;
    }) || null;
  }
  if (!el) return { found: false };
  el.scrollIntoView({ block: 'center', inline: 'center' });
  const r = el.getBoundingClientRect();
  return { found: r.width > 0 && r.height > 0, x: r.left + r.width / 2, y: r.top + r.height / 2 };
})(` + string(payload) + `)`
}
