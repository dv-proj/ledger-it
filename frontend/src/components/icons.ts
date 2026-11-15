// Контуры иконок (viewBox 16x16), рисуются stroke-ом
export const ICONS = {
  open: ['M1.5 4.5h4l1.5 1.5h7.5v7.5h-13z'],
  create: ['M3.5 1.5h6l3 3v10h-9z', 'M8 7v5', 'M5.5 9.5h5'],
  close: ['M3.5 1.5h6l3 3v10h-9z', 'M5.8 7.3l4.4 4.4', 'M10.2 7.3l-4.4 4.4'],
} as const

export type IconName = keyof typeof ICONS
