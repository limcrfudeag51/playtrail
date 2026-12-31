// The picture an iPhone or iPad shows while the home-screen app opens. Without one, light mode goes from black to an empty white screen.
// iOS wants exactly the size of this screen and keeps one picture from the moment Playtrail is added to the home screen, so it is drawn here
// (a file per device would be dozens). See-through around the logo: iOS puts its own white or black behind it, so it fits light and dark.
export async function startupImage() {
  const mark = new Image(); mark.src = '/icons/mark.svg'; await mark.decode();
  const w = Math.min(screen.width, screen.height), h = Math.max(screen.width, screen.height), r = devicePixelRatio; // shortcut: portrait only, add landscape when iPad users ask
  const c = document.createElement('canvas'); c.width = w * r; c.height = h * r;
  const mw = 96 * r, mh = mw * 216 / 340; // the proportions of mark.svg
  c.getContext('2d').drawImage(mark, (c.width - mw) / 2, (c.height - mh) / 2, mw, mh);
  const l = document.createElement('link'); l.rel = 'apple-touch-startup-image'; l.href = c.toDataURL();
  l.media = `(device-width:${w}px) and (device-height:${h}px) and (-webkit-device-pixel-ratio:${r}) and (orientation:portrait)`;
  document.head.append(l);
}
