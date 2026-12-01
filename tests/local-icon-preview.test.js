const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function makeStudio() {
  const revoked = [];
  const URL = {createObjectURL: file => `blob:${file.webkitRelativePath}`, revokeObjectURL: url => revoked.push(url)};
  const context = {URL, setTimeout, clearTimeout};
  vm.createContext(context);
  vm.runInContext(fs.readFileSync('web/app.js', 'utf8'), context);
  return {app: context.studio(), revoked};
}

function file(path, text = '') {
  return {webkitRelativePath: path, size: text.length, text: async () => text};
}

test('previews icons listed in one local theme and replaces old blobs', async () => {
  const {app, revoked} = makeStudio();
  const index = file('Theme/index.theme', '[Icon Theme]\nDirectories=scalable/places,scalable/apps\n[scalable/places]\nSize=48');
  await app.previewLocalIcons([index, file('Theme/scalable/places/folder.svg'), file('Theme/scalable/apps/utilities-terminal.png'), file('Theme/unlisted/internet-web-browser.svg')]);
  assert.equal(app.previewIconSet, 'local-preview');
  assert.equal(app.iconURL('local-preview', 'folder'), 'blob:Theme/scalable/places/folder.svg');
  assert.equal(app.iconURL('local-preview', 'browser'), '');
  await app.previewLocalIcons([index, file('Theme/scalable/places/folder.png')]);
  assert.equal(app.iconURL('local-preview', 'folder'), 'blob:Theme/scalable/places/folder.png');
  assert.equal(revoked.length, 2);
});

test('rejects invalid theme without replacing the existing preview', async () => {
  const {app} = makeStudio();
  app.notify = message => { app.message = message; };
  await app.previewLocalIcons([file('Theme/index.theme', '[Icon Theme]\nDirectories=../unsafe\n'), file('Theme/folder.svg')]);
  assert.match(app.message, /non sono valide/);
  assert.equal(app.previewIconSet, '');
});
