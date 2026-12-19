import assert from 'node:assert/strict';
import { existsSync, readFileSync, readdirSync } from 'node:fs';

const read = (file) => readFileSync(new URL(`../${file}`, import.meta.url), 'utf8').replaceAll('\r\n', '\n');
const fields = [
  ['AGENTS.md', /JackNiu2026\/ccbox/],
  ['Makefile', /^all: cage$/m],
  ['Makefile', /^install:\s*\n\t@.*ccbox\.org.*\n\t@exit 1$/m],
  ['Makefile', /\.\/cmd\/cage$/m],
  ['scripts/build-app.sh', /^app_name=CCBox$/m],
  ['scripts/build-app.sh', /^bundle_id=org\.ccbox\.desktop$/m],
  ['scripts/build-app.sh', /desktop\/CCBox\.swift\b/],
  ['scripts/build-linux.sh', /desktop\/linux\/ccbox-desktop\.c\b/],
  ['desktop/windows/CCBox.Windows.csproj', /<Product>CCBox<\/Product>/],
  ['desktop/windows/CCBox.Windows.csproj', /<AssemblyName>Cage<\/AssemblyName>/],
  ['desktop/windows/CCBox.Windows.csproj', /DestinationFiles="\$\(PublishDir\)CCBox\.exe"/],
  ['desktop/windows/Backend.cs', /AppContext\.BaseDirectory, "resources", "ccbox-core\.exe"/],
  ['scripts/build-windows.ps1', /'ccbox-core\.exe'\), '\.\/cmd\/cage'/],
  ['scripts/build-client-windows.ps1', /'ccbox-core\.exe'\), '\.\/cmd\/cage-client'/],
  ['packaging/windows/CCBox.nsi', /^!define MUI_FINISHPAGE_RUN "\$INSTDIR\\CCBox\.exe"$/m],
  ['scripts/guest-os/guest-clipboard-windows/CCBox.GuestClipboard.csproj', /<AssemblyName>Cage\.GuestClipboard<\/AssemblyName>/],
  ['packaging/windows/CCBox.nsi', /^!define MUI_ICON "CCBox\.ico"$/m],
  ['packaging/windows/CCBox.nsi', /^VIAddVersionKey \/LANG=1033 "ProductName" "CCBox"$/m],
  ['packaging/windows/CCBox.nsi', /^InstallDir "\$LOCALAPPDATA\\Programs\\CCBox"$/m],
  ['packaging/linux/org.ccbox.desktop.desktop', /^Name=CCBox$/m],
  ['packaging/linux/org.ccbox.desktop.desktop', /^Exec=\/usr\/bin\/ccbox-desktop$/m],
  ['ui/index.html', /<title>CCBox<\/title>/],
  ['ui/index.html', /rel="icon"[^>]+href="\/ccbox\.svg"/],
  ['ui/src/appearance-settings.jsx', /\.ccbox-theme\.json/],
  ['scripts/guest-os/build-macos-project-access.sh', /<key>CFBundleDisplayName<\/key><string>CCBox Project Access<\/string>/],
  ['scripts/ccbox-sync.mjs', /['"]\.\/ccbox-sync\.json['"]/],
  ['mobile/android/AndroidManifest.xml', /android:icon="@drawable\/ccbox_icon"/],
  ['mobile/android/package.sh', /drawable-nodpi\/ccbox_icon\.png/],
  ['mobile/android/src/io/github/leexeo/cage/mobile/MainActivity.java', /getIdentifier\("ccbox_" \+ resource,/],
  ['mobile/ios/CCBoxMobile.xcodeproj/project.pbxproj', /path = CCBoxMobile\.swift;/],
];
for (const [file, expected] of fields) {
  assert.match(read(file), expected, `${file} does not declare the expected CCBox identity (${expected}).`);
}
for (const file of [
  'desktop/CCBox.swift', 'desktop/linux/ccbox-desktop.c', 'desktop/windows/MainWindow.cs',
  'ui/src/diagnostics.jsx', 'internal/workbench/diagnostics.go',
]) {
  assert.ok(read(file).includes('CCBox-diagnostics.zip'), `${file} must use the CCBox diagnostic filename.`);
}
// Check exact spelling even on a case-insensitive checkout.
for (const file of [
  'desktop/CCBox.swift', 'desktop/linux/ccbox-desktop.c', 'packaging/windows/CCBox.ico',
  'scripts/guest-os/ccbox-macos-editor', 'mobile/ios/CCBoxMobile/CCBoxMobile.swift',
  'www/src/components/CCBoxHome.astro', 'www/src/styles/ccbox.css', 'www/src/i18n/ccbox.ts',
  ...['back', 'close', 'computer', 'gear', 'menu'].map(name => `mobile/android/res/drawable/ccbox_${name}.xml`),
]) {
  const url = new URL(`../${file}`, import.meta.url);
  assert.ok(readdirSync(new URL('.', url)).includes(file.split('/').at(-1)), `Missing or incorrectly capitalized: ${file}`);
}
const mobileBuild = read('mobile/build.sh');
const icon = JSON.parse(read('mobile/ios/AppIcon.json')).images[0].filename;
assert.ok(mobileBuild.includes(`cp ios/ccBox-AppIcon.png "$icon/${icon}"`));
for (const suffix of ['', 'Basic']) {
  const scheme = `CCBoxMobile${suffix}`;
  const xml = read(`mobile/ios/CCBoxMobile.xcodeproj/xcshareddata/xcschemes/${scheme}.xcscheme`);
  assert.ok(xml.includes('ReferencedContainer="container:CCBoxMobile.xcodeproj"'));
  assert.ok(xml.includes(`BuildableName="CageMobile${suffix}.app"`), `${scheme} must keep its signed product name`);
}
assert.ok(!existsSync(new URL('../scripts/upstream-install.sh', import.meta.url)), 'The upstream installer must not ship in the CCBox checkout.');
console.log('Verified CCBox branding, build entry points and compatible product names.');
