// Ustawia motyw (jasny/ciemny), tryb prywatny i język dokumentu przed
// załadowaniem aplikacji, żeby strona nie mignęła w złym motywie.
;(function () {
  try {
    var theme = localStorage.getItem('sm.theme') || 'system'
    var dark = theme === 'dark' || (theme === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches)
    var root = document.documentElement
    root.dataset.theme = dark ? 'dark' : 'light'
    if (localStorage.getItem('sm.privacy') === '1') root.classList.add('privacy-on')
    var lang = localStorage.getItem('sm.language')
    if (lang) root.lang = lang
    var meta = document.querySelector('meta[name="theme-color"]')
    if (meta) meta.setAttribute('content', dark ? '#121417' : '#f6f7f9')
  } catch (e) {
    /* brak localStorage - zostaje motyw jasny */
  }
})()
