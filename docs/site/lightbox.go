// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Lightbox del sito: un clic su una schermata (figure > a) la mostra
// ingrandita sopra la pagina, con didascalia; si chiude con ×, Esc o un clic
// fuori dall'immagine, e con ← → si passa alle altre schermate della pagina.
// Senza JavaScript il collegamento apre l'immagine come prima.

package main

const lightboxJS = `// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
// Lightbox delle schermate.
(function () {
  var it = (document.documentElement.lang || '').indexOf('it') === 0;
  var T = it ? {close: 'Chiudi', prev: 'Precedente', next: 'Successiva', dlg: 'Schermata'}
             : {close: 'Close', prev: 'Previous', next: 'Next', dlg: 'Screenshot'};
  var box, img, cap, count, links = [], cur = -1, back = null;
  function build() {
    box = document.createElement('div');
    box.className = 'lb';
    box.hidden = true;
    box.setAttribute('role', 'dialog');
    box.setAttribute('aria-modal', 'true');
    box.setAttribute('aria-label', T.dlg);
    box.innerHTML = '<button class="lb-x" type="button"></button>' +
      '<button class="lb-p" type="button">‹</button><button class="lb-n" type="button">›</button>' +
      '<figure><img alt=""><figcaption><span class="lb-c"></span> <span class="lb-k"></span></figcaption></figure>';
    document.body.appendChild(box);
    img = box.querySelector('img'); cap = box.querySelector('.lb-c'); count = box.querySelector('.lb-k');
    var x = box.querySelector('.lb-x'), p = box.querySelector('.lb-p'), n = box.querySelector('.lb-n');
    x.textContent = '×'; x.title = T.close; x.setAttribute('aria-label', T.close);
    p.title = T.prev; p.setAttribute('aria-label', T.prev);
    n.title = T.next; n.setAttribute('aria-label', T.next);
    x.addEventListener('click', close);
    p.addEventListener('click', function (e) { e.stopPropagation(); show(cur - 1); });
    n.addEventListener('click', function (e) { e.stopPropagation(); show(cur + 1); });
    box.addEventListener('click', function (e) { if (e.target !== img) close(); });
    document.addEventListener('keydown', function (e) {
      if (box.hidden) return;
      if (e.key === 'Escape') { e.preventDefault(); close(); }
      else if (e.key === 'ArrowLeft') { e.preventDefault(); show(cur - 1); }
      else if (e.key === 'ArrowRight') { e.preventDefault(); show(cur + 1); }
      else if (e.key === 'Tab') { // il focus resta nella lightbox
        var f = [].slice.call(box.querySelectorAll('button')).filter(function (b) { return !b.hidden; });
        var i = f.indexOf(document.activeElement);
        e.preventDefault();
        f[(i + (e.shiftKey ? f.length - 1 : 1)) % f.length].focus();
      }
    });
  }
  function show(i) {
    if (!links.length) return;
    cur = (i + links.length) % links.length;
    var a = links[cur], fc = a.closest('figure').querySelector('figcaption');
    img.src = a.getAttribute('href');
    img.alt = fc ? fc.textContent : '';
    cap.textContent = fc ? fc.textContent : '';
    count.textContent = links.length > 1 ? '(' + (cur + 1) + '/' + links.length + ')' : '';
    box.querySelector('.lb-p').hidden = box.querySelector('.lb-n').hidden = links.length < 2;
  }
  function open(a) {
    if (!box) build();
    links = [].slice.call(document.querySelectorAll('main figure > a[href$=".png"]'));
    back = a;
    show(links.indexOf(a));
    box.hidden = false;
    document.documentElement.classList.add('lb-on');
    box.querySelector('.lb-x').focus();
  }
  function close() {
    box.hidden = true;
    img.removeAttribute('src');
    document.documentElement.classList.remove('lb-on');
    if (back) back.focus();
  }
  document.addEventListener('click', function (e) {
    var a = e.target.closest && e.target.closest('main figure > a[href$=".png"]');
    if (!a || e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    open(a);
  });
})();
`

const lightboxCSS = `
main figure > a { cursor: zoom-in; }
html.lb-on { overflow: hidden; }
.lb { position: fixed; inset: 0; z-index: 50; display: flex; align-items: center; justify-content: center;
  background: rgba(5, 7, 10, 0.94); padding: 48px 64px; cursor: zoom-out; }
.lb[hidden] { display: none; }
.lb figure { margin: 0; max-width: 100%; max-height: 100%; display: flex; flex-direction: column; align-items: center; }
.lb img { max-width: 100%; max-height: calc(100vh - 140px); border-radius: 8px; border: 1px solid #2a313c; cursor: default;
  background: #0e1014; box-shadow: 0 10px 40px rgba(0, 0, 0, 0.5); }
.lb figcaption { color: #e6e9ef; text-align: center; margin-top: 10px; font-size: 15px; max-width: 900px; }
.lb .lb-k { color: #9aa4b2; }
.lb button { position: absolute; border: 1px solid #2a313c; background: rgba(22, 26, 33, 0.9); color: #e6e9ef;
  border-radius: 50%; width: 42px; height: 42px; font-size: 26px; line-height: 1; cursor: pointer; }
.lb button:hover, .lb button:focus-visible { border-color: #4fd1c5; color: #4fd1c5; outline: none; }
.lb .lb-x { top: 12px; right: 14px; }
.lb .lb-p { left: 12px; top: 50%; transform: translateY(-50%); }
.lb .lb-n { right: 12px; top: 50%; transform: translateY(-50%); }
.lb button[hidden] { display: none; }
@media (max-width: 700px) {
  .lb { padding: 56px 8px 16px; }
  .lb .lb-p, .lb .lb-n { top: auto; bottom: 10px; transform: none; }
  .lb img { max-height: calc(100vh - 170px); }
}
`
