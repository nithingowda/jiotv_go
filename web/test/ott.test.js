const source = require('fs').readFileSync('static/internal/ott.js', 'utf8');

afterEach(() => {
  document.body.replaceChildren();
  history.replaceState(null, '', '/');
});

test('catalogue filters titles and recovers from empty results', () => {
  document.body.innerHTML = '<input data-ott-search><a data-ott-entry><h2>News</h2></a><p data-ott-empty></p>';
  window.eval(source);
  const input = document.querySelector('input');
  for (const term of ['movie', ' NEWS ', '']) {
    input.value = term;
    input.dispatchEvent(new Event('input'));
    expect(document.querySelector('a').hidden).toBe(term === 'movie');
    expect(document.querySelector('p').hidden).toBe(term !== 'movie');
  }
});

test('direct OTT link and live navigation keep searches independent', () => {
  history.replaceState(null, '', '/#ott');
  document.body.innerHTML = '<nav><a href="#live"></a><a href="#ott"></a></nav><div id="live-panel"></div><section id="ott-panel"><input data-ott-search><a data-ott-entry><strong>Sun NXT</strong></a><p data-ott-empty></p></section>';
  window.eval(source);
  expect(document.querySelector('#live-panel').hidden).toBe(true);
  expect(document.querySelector('[aria-current]').hash).toBe('#ott');
  history.replaceState(null, '', '/#live');
  window.dispatchEvent(new Event('hashchange'));
  expect(document.querySelector('#ott-panel').hidden).toBe(true);
  expect(document.querySelector('#live-panel').hidden).toBe(false);
});

test('live filter works together with title search', () => {
  document.body.innerHTML = `
    <input data-ott-search><input type="checkbox" data-live-only>
    <a data-ott-entry data-live-channel><h2>Sun News</h2></a>
    <a data-ott-entry><h2>Movie</h2></a><p data-ott-empty></p>`;
  window.eval(source);
  const [search, toggle] = document.querySelectorAll('input');
  const [channel, movie] = document.querySelectorAll('a');
  toggle.click();
  expect(channel.hidden).toBe(false);
  expect(movie.hidden).toBe(true);
  search.value = 'Movie';
  search.dispatchEvent(new Event('input'));
  expect(document.querySelector('p').hidden).toBe(false);
  toggle.click();
  expect(movie.hidden).toBe(false);
  expect(channel.hidden).toBe(true);
});
