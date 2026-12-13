/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{vue,js}'],
  theme: {
    extend: {
      colors: {
        // 一套克制的配色：会计工具不需要花哨
        ink: '#1c1c1e',
        paper: '#f7f7f8',
      },
    },
  },
  plugins: [],
}
