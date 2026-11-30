/* go-dist site: copy buttons and the terminal transcript animation.
   Everything here is an enhancement. Without it, every command and transcript is
   already complete text in the page, and no copy button is shown. */
(function () {
  'use strict';

  var reduceMotion = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  /* ---- Copy buttons ---- */

  var status = document.createElement('div');
  status.className = 'sr-only';
  status.setAttribute('role', 'status');
  status.setAttribute('aria-live', 'polite');
  document.body.appendChild(status);

  function announce(message) {
    status.textContent = '';
    window.setTimeout(function () { status.textContent = message; }, 50);
  }

  function selectText(node) {
    var selection = window.getSelection();
    var range = document.createRange();
    range.selectNodeContents(node);
    selection.removeAllRanges();
    selection.addRange(range);
  }

  function copyText(text, source) {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      return navigator.clipboard.writeText(text);
    }
    return new Promise(function (resolve, reject) {
      try {
        selectText(source);
        if (document.execCommand('copy')) { resolve(); } else { reject(new Error('copy refused')); }
      } catch (err) { reject(err); }
    });
  }

  Array.prototype.forEach.call(document.querySelectorAll('.cmd'), function (box) {
    var code = box.querySelector('code');
    if (!code) { return; }
    var text = code.textContent.trim();
    var button = document.createElement('button');
    button.type = 'button';
    button.className = 'copy';
    button.textContent = 'Copy';
    button.setAttribute('aria-label', 'Copy: ' + (text.length > 60 ? text.slice(0, 57) + '...' : text));
    var timer;
    button.addEventListener('click', function () {
      copyText(text, code).then(function () {
        button.textContent = 'Copied';
        announce('Copied to the clipboard');
      }, function () {
        selectText(code);
        button.textContent = 'Press Ctrl+C';
        announce('Copying failed. The text is selected; press Control C to copy it.');
      }).then(function () {
        window.clearTimeout(timer);
        timer = window.setTimeout(function () { button.textContent = 'Copy'; }, 1800);
      });
    });
    box.appendChild(button);
  });

  /* ---- Transcript animation ---- */

  function textNodes(root) {
    var walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    var nodes = [];
    while (walker.nextNode()) { nodes.push(walker.currentNode); }
    return nodes;
  }

  function isCommand(node) {
    return node.parentNode && node.parentNode.classList && node.parentNode.classList.contains('c');
  }

  function animate(figure) {
    var wrap = figure.querySelector('.term-wrap');
    var real = wrap && wrap.querySelector('pre');
    var realCode = real && real.querySelector('.term-text');
    if (!realCode) { return; }

    var layer = document.createElement('pre');
    layer.className = 'term-anim';
    layer.setAttribute('aria-hidden', 'true');
    var code = realCode.cloneNode(true);
    code.classList.remove('term-text');
    layer.appendChild(code);

    var steps = textNodes(code).map(function (node) {
      var full = node.nodeValue;
      node.nodeValue = '';
      return { node: node, full: full, typed: isCommand(node) };
    });

    // Long transcripts type faster, so none takes more than a few seconds.
    var typedChars = steps.reduce(function (n, step) { return n + (step.typed ? step.full.length : 0); }, 0);
    var perChar = Math.max(8, Math.min(22, Math.floor(3500 / Math.max(typedChars, 1))));

    function finish() {
      if (layer.parentNode) { layer.parentNode.removeChild(layer); }
      figure.classList.remove('is-animated');
    }

    real.addEventListener('scroll', function () { layer.scrollLeft = real.scrollLeft; });
    wrap.appendChild(layer);
    figure.classList.add('is-animated');

    var index = 0;
    function next() {
      try {
        if (index >= steps.length) { window.setTimeout(finish, 600); return; }
        var step = steps[index];
        if (!step.typed) {
          step.node.nodeValue = step.full;
          index += 1;
          window.setTimeout(next, step.full.indexOf('\n') === -1 ? 0 : 120);
          return;
        }
        var shown = 0;
        (function type() {
          try {
            shown += 1;
            step.node.nodeValue = step.full.slice(0, shown);
            if (shown < step.full.length) { window.setTimeout(type, perChar); return; }
            index += 1;
            window.setTimeout(next, 300);
          } catch (err) { finish(); }
        })();
      } catch (err) { finish(); }
    }
    next();
  }

  var figures = document.querySelectorAll('[data-transcript]');
  if (!reduceMotion && 'IntersectionObserver' in window) {
    var observer = new IntersectionObserver(function (entries) {
      entries.forEach(function (entry) {
        if (entry.isIntersecting) {
          observer.unobserve(entry.target);
          animate(entry.target);
        }
      });
    }, { threshold: 0.4 });
    Array.prototype.forEach.call(figures, function (figure) { observer.observe(figure); });
  }
})();
