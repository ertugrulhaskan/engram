// engram.im — cookie consent + Google Analytics (loads ONLY after opt-in).
// Plain classic script, no modules and no dependencies (loaded with `defer`).
// Used by index, privacy and the 404 page, so it must not assume any other element.
//
// Analytics cookies are non-essential, so gtag.js is not requested until the visitor
// clicks Accept (and on later visits while the saved choice is still valid). Declining
// never loads it. Withdrawing later (footer "Cookie settings" -> Decline) silences a
// script that is already on the page and removes the cookies it wrote.
//
// The choice is saved in localStorage as JSON {"v":"accepted"|"declined","t":<ms>}. It is
// only trusted for 6 months; an older, malformed, future-dated or plain-string value
// (the pre-date format) counts as undecided, so the banner asks again.
(function () {
  var GA_ID = 'G-V97M01VZNY';
  var KEY = 'cookie-consent';
  var OPT_OUT = 'ga-disable-' + GA_ID; // Google's documented opt-out flag on `window`
  var banner = document.getElementById('cookie-banner');
  var opener = null; // the footer link that re-opened the banner, to hand focus back to

  // --- the saved choice -------------------------------------------------------------
  // 'accepted' | 'declined' | null (undecided). Re-read on every use, never cached, so a
  // choice made in another tab is seen here.
  // `memo` holds the record in memory only when saving it to localStorage failed (blocked
  // or full), so an Accept still holds for this page instead of being undone at the next sync.
  var memo = null;
  function read() {
    var raw = memo;
    if (raw === null) { try { raw = localStorage.getItem(KEY); } catch (e) {} }
    if (!raw) return null;
    var o;
    try { o = JSON.parse(raw); } catch (e) { return null; }
    if (!o || (o.v !== 'accepted' && o.v !== 'declined') || typeof o.t !== 'number' || !isFinite(o.t)) return null;
    var now = Date.now();
    if (o.t > now + 86400000) return null; // dated in the future: not trustworthy
    var until = new Date(o.t);
    until.setMonth(until.getMonth() + 6);
    return now < until.getTime() ? o.v : null;
  }
  function write(v) {
    var rec = JSON.stringify({ v: v, t: Date.now() });
    try { localStorage.setItem(KEY, rec); memo = null; } catch (e) { memo = rec; }
  }

  // --- the banner -------------------------------------------------------------------
  // Fixed to the bottom; reserve equal space on the body so it never overlaps the footer
  // (re-measured on resize since it wraps on small screens).
  function shown() { return !!banner && !banner.classList.contains('hidden'); }
  function pad() { document.body.style.paddingBottom = shown() ? banner.offsetHeight + 'px' : ''; }
  function show() { if (banner) { banner.classList.remove('hidden'); pad(); } }
  function hide() {
    if (banner) banner.classList.add('hidden');
    document.body.style.paddingBottom = '';
    if (opener) { opener.focus(); opener = null; }
  }

  // --- Google Analytics -------------------------------------------------------------
  function setOptOut(v) { window[OPT_OUT] = v; }

  // Expires `_ga` and every `_ga_*`. Google writes them on the widest domain the browser
  // accepts (`.example.com` when the page is on `www.example.com`) and a page cannot read
  // back which domain a cookie was set on, so each one is expired on the host itself and
  // on every parent domain. The ones that do not match are ignored by the browser.
  function removeCookies() {
    var names = document.cookie.split(';')
      .map(function (c) { return c.split('=')[0].trim(); })
      .filter(function (n) { return n === '_ga' || n.indexOf('_ga_') === 0; });
    var labels = location.hostname.split('.');
    var domains = [''];
    labels.forEach(function (_, i) { domains.push('.' + labels.slice(i).join('.')); });
    names.forEach(function (n) {
      domains.forEach(function (d) {
        document.cookie = n + '=; expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/' + (d ? '; domain=' + d : '');
      });
    });
  }

  // gtag.js cannot be unloaded, so it is silenced with the opt-out flag and the cookies
  // it wrote are removed. The next page load never requests it.
  var stopped = false; // GA was silenced on this page, so a later Accept must start it again
  function stop() { stopped = true; setOptOut(true); removeCookies(); }

  function loadGA() {
    setOptOut(false); // lifts a Decline made earlier on this page
    if (window.__gaLoaded) {
      // Accept after a Decline: gtag.js is already here, so re-run config to count the page
      // and write the cookies again.
      if (stopped) { stopped = false; gtag('config', GA_ID); }
      return;
    }
    window.__gaLoaded = true;
    stopped = false;
    var s = document.createElement('script');
    s.async = true;
    s.src = 'https://www.googletagmanager.com/gtag/js?id=' + GA_ID;
    document.head.appendChild(s);
    window.dataLayer = window.dataLayer || [];
    window.gtag = function () { dataLayer.push(arguments); };
    gtag('js', new Date());
    gtag('config', GA_ID);
  }

  // Bring this tab in line with the saved choice. Called on load, when the tab becomes
  // visible, on a storage change from another tab, and before every event. Another tab
  // accepting starts GA here too, which is the choice the visitor made.
  function sync() {
    var c = read();
    if (c === 'accepted') {
      loadGA();
      if (shown() && !opener) hide();
    } else {
      stop();
      if (c === null) show(); // undecided (or lapsed): ask
      else if (shown() && !opener) hide(); // declined in another tab
    }
    return c;
  }

  // The one analytics event this site sends. Re-reads the saved choice first, so a
  // withdrawal in another tab is honoured, and sends nothing (no queue either) unless
  // the visitor has accepted.
  function track(name, params) {
    if (sync() !== 'accepted' || typeof window.gtag !== 'function') return;
    gtag('event', name, params);
  }

  window.engramConsent = { track: track };

  sync();

  var accept = document.getElementById('cookie-accept');
  var decline = document.getElementById('cookie-decline');
  if (accept) accept.addEventListener('click', function () { write('accepted'); loadGA(); hide(); });
  if (decline) decline.addEventListener('click', function () { write('declined'); stop(); hide(); });
  document.querySelectorAll('[data-cookie-settings]').forEach(function (a) {
    a.classList.remove('hidden'); // shipped hidden: without this script the button would do nothing
    a.addEventListener('click', function (e) {
      e.preventDefault();
      opener = a;
      show();
      if (decline) decline.focus();
    });
  });
  document.addEventListener('keydown', function (e) {
    // Escape closes a banner that was re-opened; one that is asking for a first answer stays.
    if (e.key === 'Escape' && opener && shown() && read() !== null) hide();
  });
  document.addEventListener('visibilitychange', function () { if (!document.hidden) sync(); });
  window.addEventListener('storage', function (e) { if (e.key === KEY || e.key === null) sync(); });
  window.addEventListener('resize', pad);
})();
