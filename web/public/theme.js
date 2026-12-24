// Theme and language before the first paint (last known settings, see
// context/app-context.tsx). A file of its own: the Content-Security-Policy of
// the app allows no inline scripts.
(function () {
  try {
    var l = localStorage.getItem('your_spoti:language')
    if (l) document.documentElement.lang = l
  } catch {}
  var m = 'follow'
  try {
    m = localStorage.getItem('ys-dark-mode') || 'follow'
  } catch {}
  if (m === 'dark' || (m === 'follow' && window.matchMedia('(prefers-color-scheme: dark)').matches)) {
    document.documentElement.classList.add('dark')
  } else {
    var t = document.querySelector('meta[name="theme-color"]')
    if (t) t.content = '#eef3f2'
  }
})()
