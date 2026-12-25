export const paths = {
  home: 'M4 3h5a1 1 0 011 1v6H3V4q0-1 1-1ZM14 3h6q1 0 1 1v6h-7ZM3 14h7v7H4q-1 0-1-1ZM14 14h7v6q0 1-1 1h-6Z',
  key: 'M11 13a6 6 0 1 1 2.6 2.4L11 18H8v3H3v-4Z M17 7h.1',
  chart:
    'M3 19V12q0-1 1-1h2q1 0 1 1v7q0 1-1 1H4q-1 0-1-1Zm7 0V8q0-1 1-1h2q1 0 1 1v11q0 1-1 1h-2q-1 0-1-1Zm7 0V4q0-1 1-1h2q1 0 1 1v15q0 1-1 1h-2q-1 0-1-1Z',
  signal:
    'M8.5 8a5.5 5.5 0 000 8M15.5 8a5.5 5.5 0 010 8M5.5 5a9.5 9.5 0 000 14M18.5 5a9.5 9.5 0 010 14 M14 12a2 2 0 11-4 0 2 2 0 014 0Z',
  card: 'M4 5h16q2 0 2 2v10q0 2-2 2H4q-2 0-2-2V7q0-2 2-2ZM2 9h20M6 15h4',
  people: 'M14 8a4 4 0 11-8 0 4 4 0 018 0ZM2 20a8 6 0 0116 0ZM17 5a3 3 0 010 6m1 3q4 1 4 5',
  image: 'M5 3h14q2 0 2 2v14q0 2-2 2H5q-2 0-2-2V5q0-2 2-2ZM3 17l6-6 5 5 3-3 4 4M17 8a2 2 0 11-4 0 2 2 0 014 0Z',
  connect: 'M7 13l-2 2a3 3 0 004 4l3-3m5-5 2-2a3 3 0 00-4-4l-3 3M8 16l8-8M3 7h4V3m14 14h-4v4',
  gift: 'M3 8h18v4H3zM5 12v9h14v-9M12 8v13M12 8C3 8 5 1 9 3q2 1 3 5C21 8 19 1 15 3q-2 1-3 5Z',
  user: 'M16 7a4 4 0 11-8 0 4 4 0 018 0ZM4 20a8 6 0 0116 0q-8 2-16 0Z',
  moon: 'M20.7 14A9 9 0 1110 3.3 8.3 8.3 0 0020.7 14Z',
  sun: 'M17 12a5 5 0 11-10 0 5 5 0 0110 0ZM12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5',
  fold: 'M4 3h16q1 0 1 1v16q0 1-1 1H4q-1 0-1-1V4q0-1 1-1ZM9 3v18m8-12-3 3 3 3',
  wallet: 'M19 8V4L5 6Q3 6 3 9v9q0 2 2 2h14q2 0 2-2V10q0-2-2-2H4m17 4h-5a2 2 0 000 4h5',
  dollar: 'M22 12a10 10 0 11-20 0 10 10 0 0120 0ZM15 8h-4a2 2 0 000 4h2a2 2 0 010 4H9m3-10v2m0 8v2',
  cube: 'M3 7l9-5 9 5v10l-9 5-9-5ZM3 7l9 5 9-5m-9 5v10M7.5 4.5l9 5',
  stack: 'M2 7l10-5 10 5-10 5ZM2 12l10 5 10-5M2 17l10 5 10-5',
  zap: 'M14 2 4 14h7l-1 8 10-13h-7Z',
  clock: 'M21 12a9 9 0 11-18 0 9 9 0 0118 0ZM12 6v6l4 2',
  chev: 'm9 6 6 6-6 6',
  down: 'm6 9 6 6 6-6',
  arrow: 'M5 12h14m-6-6 6 6-6 6',
  bell: 'M18 10c0-9-12-9-12 0 0 6-5 6-2 8h16c3-2-2-2-2-8ZM10 21h4M12 3V2',
  plus: 'M4 12h16M12 4v16',
  date: 'M4 5h16q1 0 1 1v14q0 1-1 1H4q-1 0-1-1V6q0-1 1-1ZM7 3v4m10-4v4M3 10h18M8 15h3',
  refresh: 'M3 10a9 9 0 0116-4l2 3M21 4v5h-5M21 14a9 9 0 01-16 4l-2-3m0 5v-5h5',
  globe: 'M22 12a10 10 0 11-20 0 10 10 0 0120 0ZM2 12h20M12 2c-6 4-6 16 0 20 6-4 6-16 0-20Z',
  eye: 'M2 12q10-15 20 0-10 15-20 0Zm13 0a3 3 0 11-6 0 3 3 0 016 0Z',
  diag: 'M5 19 18 6M6 6h12v12',
  wave: 'M2 12h5l3-8 4 16 3-8h5'
}

export function curve(values: number[], x: number, y: number, dx: number, scale: number) {
  return values.reduce((path, v, i) => {
    const mid = x + dx * (i - 0.5)
    const top = y - v * scale
    return i
      ? `${path} C${mid} ${y - values[i - 1] * scale} ${mid} ${top} ${x + i * dx} ${top}`
      : `M${x} ${top}`
  }, '')
}

export function compact(value: number) {
  const unit = value >= 1e9 ? 9 : value >= 1e6 ? 6 : value >= 1e3 ? 3 : 0
  return unit
    ? (value / 10 ** unit).toFixed(value / 10 ** unit >= 100 ? 1 : 2) + ['', 'K', 'M', 'B'][unit / 3]
    : String(value)
}
