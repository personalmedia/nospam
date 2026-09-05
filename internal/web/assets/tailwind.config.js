/** Tailwind v3 config for the standalone CLI (bin/css.sh). Paths are relative to the repo root. */
module.exports = {
  content: ["./internal/web/templates/**/*.html"],
  theme: {
    extend: {
      colors: {
        accent: '#10b981',
      },
    },
  },
};
