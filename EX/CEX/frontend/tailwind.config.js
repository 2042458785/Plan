/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        up: 'rgb(var(--up-rgb) / <alpha-value>)',
        down: 'rgb(var(--down-rgb) / <alpha-value>)',
        okx: {
          black: '#000000',
          lv0: '#0D0D0D',
          lv1: '#121212',
          lv2: '#1A1A1A',
          lv3: '#242424',
          lv4: '#383838',
          lime: '#BCFF2F',
          limeDark: '#9FE212',
          green: '#25A750',
          greenLight: '#31BD65',
          red: '#EB4B6D',
          redAlt: '#E64F40',
        },
      },
      fontFamily: {
        sans: ['Inter', '-apple-system', 'BlinkMacSystemFont', 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', 'sans-serif'],
        mono: ['JetBrains Mono', 'SF Mono', 'Menlo', 'monospace'],
      },
    },
  },
  plugins: [],
}
