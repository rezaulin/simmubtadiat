// Identitas aplikasi — satu sumber: GET /api/app-info (tabel settings).
// Teks nama aplikasi tetap di-hardcode di HTML sebagai fallback (biar
// halaman langsung benar sebelum fetch selesai); file ini menimpanya
// dengan nilai dari database sehingga ganti nama cukup dari panel
// Pengaturan tanpa patch ulang 20 halaman.
(function () {
  var DEFAULTS = {
    app_name: 'SMART',
    app_long_name: 'Sistem Manajemen Terpadu Mubtadiat',
    app_sub: 'Sistem Manajemen Terpadu'
  };

  function apply(info) {
    var name = info.app_name || DEFAULTS.app_name;
    var longName = info.app_long_name || DEFAULTS.app_long_name;
    var sub = info.app_sub || DEFAULTS.app_sub;
    var full = info.app_full || (name + ' (' + longName + ')');

    window.__APP_NAME__ = name;
    window.__APP_LONG_NAME__ = longName;

    // Judul tab: "Dashboard - SMART" (segmen terakhir diganti nama singkat).
    if (document.title && document.title.indexOf(' - ') > 0) {
      document.title = document.title.replace(/ - [^-]+$/, ' - ' + name);
    }

    var map = { 'name': name, 'long': longName, 'sub': sub, 'full': full };
    Object.keys(map).forEach(function (key) {
      var els = document.querySelectorAll('[data-app-' + key + ']');
      for (var i = 0; i < els.length; i++) {
        els[i].textContent = map[key];
      }
    });
  }

  window.__applyAppBrand = apply;

  fetch('/api/app-info', { headers: { 'Accept': 'application/json' } })
    .then(function (r) { return r.ok ? r.json() : null; })
    .then(function (info) { if (info && info.app_name) apply(info); })
    .catch(function () { /* offline: biarkan fallback statis */ });
})();
