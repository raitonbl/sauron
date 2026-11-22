(function () {
  'use strict';

  var doc = JSON.parse(document.getElementById('vocabulary').textContent);
  var spec = doc.spec || {};
  var sentences = spec.sentences || [];
  var types = spec.types || [];
  var dynamicValues = spec.dynamicValues || [];
  var meta = doc.metadata || {};

  var KEYWORDS = { Given: 0, When: 1, Then: 2 };
  var ALL = '';

  var typesByName = {};
  types.forEach(function (t) { typesByName[t.name] = t; });

  var state = { view: 'sentences', query: '', source: ALL, sort: 'keyword', sourceQuery: '' };
  var open = {};

  function $(id) { return document.getElementById(id); }

  // h builds an element; text is always set as text, never parsed as markup.
  function h(tag, attrs) {
    var el = document.createElement(tag);
    Object.keys(attrs || {}).forEach(function (k) {
      var v = attrs[k];
      if (v === null || v === undefined || v === false) return;
      if (k === 'class') el.className = v;
      else if (k === 'text') el.textContent = v;
      else if (k.slice(0, 2) === 'on') el.addEventListener(k.slice(2), v);
      else el.setAttribute(k, v === true ? '' : v);
    });
    for (var i = 2; i < arguments.length; i++) {
      var c = arguments[i];
      if (c === null || c === undefined || c === false) continue;
      (Array.isArray(c) ? c : [c]).forEach(function (n) {
        el.appendChild(typeof n === 'string' ? document.createTextNode(n) : n);
      });
    }
    return el;
  }

  function icon(name) { return $('icon-' + name).content.firstElementChild.cloneNode(true); }

  function words(q) { return q.trim().toLowerCase().split(/\s+/).filter(Boolean); }

  function matches(ws, hay) {
    hay = hay.toLowerCase();
    return ws.every(function (w) { return hay.indexOf(w) >= 0; });
  }

  function keywordOf(s) { return KEYWORDS.hasOwnProperty(s.keyword) ? KEYWORDS[s.keyword] : 3; }

  function cmp(a, b) { return a < b ? -1 : a > b ? 1 : 0; }

  var SORTS = {
    keyword: function (a, b) { return keywordOf(a) - keywordOf(b) || cmp(a.text, b.text) || cmp(a.source, b.source); },
    text: function (a, b) { return cmp(a.text, b.text) || keywordOf(a) - keywordOf(b) || cmp(a.source, b.source); },
    source: function (a, b) { return cmp(a.source, b.source) || keywordOf(a) - keywordOf(b) || cmp(a.text, b.text); }
  };

  // Placeholders: each distinct parameter, then the block, as {type} with its type.
  function placeholders(s) {
    var seen = {};
    var list = [];
    (s.parameters || []).forEach(function (p) {
      var key = p.name + '\u0000' + p.type;
      if (seen[key]) return;
      seen[key] = true;
      list.push({ name: p.name, type: p.type });
    });
    if (s.block) list.push({ name: s.block.kind, type: s.block.kind });
    return list;
  }

  function typeInfo(name) {
    if (typesByName[name]) return typesByName[name];
    if (name.indexOf('enum:') === 0) {
      var base = typesByName.enum || {};
      return { name: name, description: base.description || '', schema: { type: 'string', 'enum': name.slice(5).split(',') } };
    }
    return { name: name, description: '', schema: null };
  }

  function haystack(s) {
    var parts = [s.text, s.description];
    placeholders(s).forEach(function (p) { parts.push('{' + p.name + '}', '{' + p.type + '}'); });
    ((s.block && s.block.columns) || []).forEach(function (c) { parts.push(c.name, '{' + c.type + '}'); });
    return parts.join(' ');
  }

  function sentenceParts(text) {
    return text.split(/(\{[^{}]+\})/).filter(Boolean).map(function (t) {
      return /^\{[^{}]+\}$/.test(t) ? h('span', { 'class': 'ph', text: t }) : t;
    });
  }

  function keyOf(s) { return s.keyword + '\u0000' + s.text + '\u0000' + s.source; }

  function sentenceLine(s) { return s.keyword + ' ' + s.text; }

  function copyBySelection(text) {
    var was = document.activeElement;
    var area = h('textarea', { readonly: true, 'class': 'visually-hidden' });
    area.value = text;
    document.body.appendChild(area);
    area.select();
    var ok = false;
    try { ok = document.execCommand('copy'); } catch (e) { ok = false; }
    document.body.removeChild(area);
    if (was && was.focus) was.focus();
    return ok ? Promise.resolve() : Promise.reject(new Error('copy refused'));
  }

  // The clipboard API needs a secure context and permission; a page opened from a file
  // may have neither, so copying falls back to a selection.
  function copyText(text) {
    if (!navigator.clipboard) return copyBySelection(text);
    return navigator.clipboard.writeText(text).catch(function () { return copyBySelection(text); });
  }

  function copyButton(s) {
    var label = h('span', { text: 'Copy' });
    var status = h('span', { 'class': 'visually-hidden', role: 'status' });
    var btn = h('button', {
      type: 'button', 'class': 'copy', 'aria-label': 'Copy sentence: ' + sentenceLine(s),
      onclick: function () {
        copyText(sentenceLine(s)).then(function () {
          label.textContent = 'Copied';
          status.textContent = 'Sentence copied';
        }, function () {
          label.textContent = 'Copy failed';
          status.textContent = 'The sentence could not be copied';
        });
        setTimeout(function () { label.textContent = 'Copy'; status.textContent = ''; }, 2000);
      }
    }, icon('copy'), label);
    return [btn, status];
  }

  function schemaText(schema) { return schema ? JSON.stringify(schema) : ''; }

  function sentenceBody(s, id) {
    var ph = placeholders(s);
    var columns = (s.block && s.block.columns) || [];
    var example = s.example ? s.keyword + ' ' + s.example : '';
    return h('div', { 'class': 'row-body', id: id, hidden: !open[keyOf(s)] },
      h('div', { 'class': 'row-lead' }, h('p', { text: s.description || '' }), copyButton(s)),
      ph.length ? h('div', { 'class': 'section' },
        h('h4', { 'class': 'section-title', text: 'Placeholders' }),
        ph.map(function (p) {
          var t = typeInfo(p.type);
          return h('div', { 'class': 'placeholder' },
            h('code', { 'class': 'name', text: '{' + p.name + '}' }),
            h('span', { 'class': 'about', text: (p.name !== p.type ? '{' + p.type + '}: ' : '') + (t.description || '') }),
            t.schema ? h('code', { 'class': 'schema', text: schemaText(t.schema) }) : null);
        })) : null,
      columns.length ? h('div', { 'class': 'section' },
        h('h4', { 'class': 'section-title', text: 'Table columns' }),
        h('div', { 'class': 'table-scroll' }, h('table', { 'class': 'columns' },
          h('thead', null, h('tr', null,
            h('th', { scope: 'col', text: 'Column' }), h('th', { scope: 'col', text: 'Required' }), h('th', { scope: 'col', text: 'Type' }))),
          h('tbody', null, columns.map(function (c) {
            return h('tr', null,
              h('td', null, h('code', { text: c.name })),
              h('td', { text: c.required ? 'yes' : 'no' }),
              h('td', null, h('code', { 'class': 'type', text: '{' + c.type + '}' })));
          }))))) : null,
      example ? h('div', { 'class': 'section' },
        h('h4', { 'class': 'section-title', text: 'Example' }),
        h('pre', { 'class': 'example', text: example })) : null);
  }

  function sentenceRow(s, i) {
    var key = keyOf(s);
    var id = 'sentence-' + i;
    var row = h('li', { 'class': 'row' + (open[key] ? ' open' : '') });
    var body = sentenceBody(s, id);
    var toggle = h('button', {
      type: 'button', 'class': 'row-toggle', 'aria-expanded': open[key] ? 'true' : 'false', 'aria-controls': id,
      onclick: function () {
        var now = !open[key];
        if (now) open[key] = true; else delete open[key];
        row.classList.toggle('open', now);
        toggle.setAttribute('aria-expanded', now ? 'true' : 'false');
        body.hidden = !now;
      }
    },
      h('span', { 'class': 'kw kw-' + String(s.keyword).toLowerCase(), text: s.keyword }),
      h('span', { 'class': 'row-main' },
        h('code', { 'class': 'sentence' }, sentenceParts(s.text)),
        s.description ? h('span', { 'class': 'row-desc', text: s.description }) : null),
      icon('chevron'));
    row.appendChild(h('h3', { 'class': 'row-head' }, toggle));
    row.appendChild(body);
    return row;
  }

  function visibleSentences() {
    var ws = words(state.query);
    return sentences
      .filter(function (s) { return (state.source === ALL || s.source === state.source) && matches(ws, haystack(s)); })
      .sort(SORTS[state.sort] || SORTS.keyword);
  }

  function context() {
    var parts = [meta.repository, meta.engine].filter(Boolean);
    return parts.length ? ' usable with ' + parts.join(' and ') : '';
  }

  function plural(n, one, many) { return n + ' ' + (n === 1 ? one : many); }

  function renderSentences() {
    var list = visibleSentences();
    var ul = $('sentences');
    ul.replaceChildren.apply(ul, list.map(sentenceRow));
    $('count').textContent = list.length + ' of ' + plural(sentences.length, 'sentence', 'sentences') + context();
    $('empty').hidden = list.length > 0;
  }

  function renderTypes() {
    var ws = words(state.query);
    var ts = types.filter(function (t) { return matches(ws, '{' + t.name + '} ' + t.description + ' ' + schemaText(t.schema)); });
    var ds = dynamicValues.filter(function (d) { return matches(ws, d.path + ' ' + d.description); });
    var ul = $('types');
    ul.replaceChildren.apply(ul, ts.map(function (t) {
      return h('li', { 'class': 'card type-row' },
        h('code', { 'class': 'name', text: '{' + t.name + '}' }),
        h('span', { 'class': 'about' }, t.description, t.builtin ? null : [' ', h('span', { 'class': 'tag', text: 'from the configuration' })]),
        h('code', { 'class': 'schema', text: schemaText(t.schema) }));
    }));
    var dl = $('dynamic-values');
    dl.replaceChildren.apply(dl, ds.map(function (d) {
      return h('div', { 'class': 'dynamic-row' },
        h('dt', null, h('code', { text: '{{ ' + d.path + ' }}' })),
        h('dd', { text: d.description }));
    }));
    $('dynamic').hidden = ds.length === 0;
    $('count').textContent = ts.length + ' of ' + plural(types.length, 'type', 'types') + ', ' +
      ds.length + ' of ' + plural(dynamicValues.length, 'dynamic value', 'dynamic values');
    $('empty').hidden = ts.length + ds.length > 0;
  }

  function render() {
    var isSentences = state.view === 'sentences';
    $('panel-sentences').hidden = !isSentences;
    $('panel-types').hidden = isSentences;
    $('source').hidden = !isSentences;
    $('sort').hidden = !isSentences;
    $('query').placeholder = isSentences ? 'Search sentences: job status, artifact, {table}…' : 'Search types and values: duration, enum, Git…';
    if (isSentences) renderSentences(); else renderTypes();
  }

  // Tabs: arrows, Home and End move between them and select.
  var tabs = [$('tab-sentences'), $('tab-types')];
  function selectTab(tab, focus) {
    tabs.forEach(function (t) {
      var on = t === tab;
      t.setAttribute('aria-selected', on ? 'true' : 'false');
      t.tabIndex = on ? 0 : -1;
    });
    if (focus) tab.focus();
    state.view = tab.id === 'tab-types' ? 'types' : 'sentences';
    closeSources(false);
    render();
  }
  tabs.forEach(function (t, i) {
    t.addEventListener('click', function () { selectTab(t, false); });
    t.addEventListener('keydown', function (e) {
      var to = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: tabs.length - 1 }[e.key];
      if (to === undefined) return;
      e.preventDefault();
      selectTab(tabs[(to + tabs.length) % tabs.length], true);
    });
  });

  $('query').addEventListener('input', function (e) { state.query = e.target.value; render(); });
  $('sort-by').addEventListener('change', function (e) { state.sort = e.target.value; render(); });

  // Source: All, then every source with its count, narrowed by the menu's search.
  var counts = {};
  sentences.forEach(function (s) { counts[s.source] = (counts[s.source] || 0) + 1; });
  var sources = Object.keys(counts).sort(cmp);
  var sourceToggle = $('source-toggle');
  var sourceMenu = $('source-menu');

  function renderSources() {
    var q = state.sourceQuery.trim().toLowerCase();
    var options = [ALL].concat(sources).filter(function (o) { return !q || (o === ALL ? 'all' : o.toLowerCase()).indexOf(q) >= 0; });
    var ul = $('source-options');
    ul.replaceChildren.apply(ul, options.length ? options.map(function (o) {
      return h('li', null, h('button', {
        type: 'button', 'aria-pressed': state.source === o ? 'true' : 'false',
        onclick: function () { pickSource(o); }
      }, h('span', { text: o === ALL ? 'All sources' : o }), h('span', { 'class': 'n', text: String(o === ALL ? sentences.length : counts[o]) })));
    }) : [h('li', { 'class': 'none', text: 'No source matches.' })]);
  }

  function openSources() {
    sourceMenu.hidden = false;
    sourceToggle.setAttribute('aria-expanded', 'true');
    renderSources();
    $('source-query').focus();
  }

  function closeSources(focus) {
    if (sourceMenu.hidden) return;
    sourceMenu.hidden = true;
    sourceToggle.setAttribute('aria-expanded', 'false');
    state.sourceQuery = '';
    $('source-query').value = '';
    if (focus) sourceToggle.focus();
  }

  function pickSource(o) {
    state.source = o;
    $('source-label').textContent = o === ALL ? 'All' : o;
    closeSources(true);
    render();
  }

  sourceToggle.addEventListener('click', function () { if (sourceMenu.hidden) openSources(); else closeSources(true); });
  $('source-query').addEventListener('input', function (e) { state.sourceQuery = e.target.value; renderSources(); });
  sourceMenu.addEventListener('keydown', function (e) {
    if (e.key === 'Escape') { e.preventDefault(); closeSources(true); return; }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    var items = [$('source-query')].concat(Array.prototype.slice.call(sourceMenu.querySelectorAll('.source-options button')));
    var at = items.indexOf(document.activeElement);
    e.preventDefault();
    items[Math.max(0, Math.min(items.length - 1, at + (e.key === 'ArrowDown' ? 1 : -1)))].focus();
  });
  $('source-query').addEventListener('keydown', function (e) {
    if (e.key !== 'Enter') return;
    var first = sourceMenu.querySelector('.source-options button');
    if (first) { e.preventDefault(); first.click(); }
  });
  document.addEventListener('click', function (e) { if (!$('source').contains(e.target)) closeSources(false); });
  document.addEventListener('focusin', function (e) { if (!$('source').contains(e.target)) closeSources(false); });

  // Downloads, generated here from the embedded document.
  function yamlString(s) {
    var plain = s !== '' && s === s.trim() &&
      !/^[-?:,\[\]{}#&*!|>'"%@`]/.test(s) && !/: |:$| #|[\u0000-\u001f\u007f]/.test(s) &&
      !/^(true|false|yes|no|on|off|y|n|null|~)$/i.test(s) &&
      !/^[-+.]?(\d|\.inf|\.nan)/i.test(s);
    if (plain) return s;
    if (!/[\u0000-\u001f\u007f]/.test(s)) return "'" + s.replace(/'/g, "''") + "'";
    return JSON.stringify(s);
  }

  function yamlBlock(s, indent) {
    var chomp = /\n$/.test(s) ? (/\n\n$/.test(s) ? '|+' : '|') : '|-';
    var body = s.replace(/\n$/, '').split('\n').map(function (l) { return l ? indent + l : ''; }).join('\n');
    return chomp + '\n' + body;
  }

  function literalOK(s) {
    return s.indexOf('\n') >= 0 && !/^[ \n]/.test(s) && !/[\u0000-\u0009\u000b-\u001f\u007f]/.test(s) && !/[ \t]\n|[ \t]$/.test(s);
  }

  function yamlScalar(v, indent) {
    if (v === null || v === undefined) return 'null';
    if (typeof v === 'string') return literalOK(v) ? yamlBlock(v, indent) : yamlString(v);
    return String(v);
  }

  function isCollection(v) { return v !== null && typeof v === 'object' && (Array.isArray(v) ? v.length : Object.keys(v).length) > 0; }

  function emptyOf(v) { return Array.isArray(v) ? '[]' : '{}'; }

  function yaml(v, indent) {
    var pad = indent;
    if (Array.isArray(v)) {
      return v.map(function (item) {
        if (isCollection(item)) {
          var inner = yaml(item, pad + '  ');
          return pad + '- ' + inner.slice(pad.length + 2);
        }
        return pad + '- ' + (item !== null && typeof item === 'object' ? emptyOf(item) : yamlScalar(item, pad + '  '));
      }).join('\n');
    }
    return Object.keys(v).map(function (k) {
      var val = v[k];
      var key = pad + yamlString(k) + ':';
      if (isCollection(val)) return key + '\n' + yaml(val, pad + '  ');
      if (val !== null && typeof val === 'object') return key + ' ' + emptyOf(val);
      return key + ' ' + yamlScalar(val, pad + '  ');
    }).join('\n');
  }

  function offer(link, text, type) {
    link.addEventListener('click', function () {
      if (link.dataset.url) URL.revokeObjectURL(link.dataset.url);
      link.dataset.url = URL.createObjectURL(new Blob([text()], { type: type }));
      link.href = link.dataset.url;
    });
  }
  offer($('download-json'), function () { return JSON.stringify(doc, null, 2) + '\n'; }, 'application/json');
  offer($('download-yaml'), function () { return yaml(doc, '') + '\n'; }, 'application/yaml');
  document.querySelector('.downloads').hidden = false;

  render();
})();
