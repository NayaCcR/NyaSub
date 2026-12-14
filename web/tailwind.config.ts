import type { Config } from "tailwindcss";
import tailwindPreset from "@nayaccr/theme/tailwind";

const config: Config = {
  presets: [tailwindPreset],
  content: [
    "./index.html",
    "./src/**/*.{ts,tsx}",
    "../../NyaStack/packages/ui/src/**/*.{ts,tsx}",
  ],
  theme: {
    container: {
      center: true,
      padding: "1rem",
      screens: {
        "2xl": "1440px",
      },
    },
  },
  plugins: [],
};

export default config;
