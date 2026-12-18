import { defineConfig, globalIgnores } from "eslint/config"
import nextVitals from "eslint-config-next/core-web-vitals"
import nextTs from "eslint-config-next/typescript"
import jsxA11y from "eslint-plugin-jsx-a11y"

import manduo from "./eslint-rules/manduo.mjs"

const eslintConfig = defineConfig([
  ...nextVitals,
  ...nextTs,
  // Barrierefreiheit (WCAG 2.2 AA): empfohlene Regeln; das Plugin registriert eslint-config-next bereits.
  {
    files: ["**/*.{jsx,tsx}"],
    rules: {
      ...jsxA11y.flatConfigs.recommended.rules,
      // Base-UI-Muster `render={<a href=… />}`: Der Inhalt kommt vom umgebenden Button.
      // Leere Links findet die axe-Prüfung im Browser.
      "jsx-a11y/anchor-has-content": "off",
      // Autofokus nur gezielt in Dialogen, Suchfeldern und Inline-Bearbeitung.
      "jsx-a11y/no-autofocus": "off",
      // Eigene Eingabe-Bausteine zählen als Feld; FieldScope verknüpft Label und Feld per ID.
      "jsx-a11y/label-has-associated-control": [
        "error",
        {
          assert: "either",
          depth: 4,
          controlComponents: [
            "Input",
            "Textarea",
            "Checkbox",
            "Switch",
            "OptionSelect",
            "SelectTrigger",
            "DateInput",
            "Slider",
            "RadioGroupItem",
            "FieldSelect",
          ],
        },
      ],
    },
  },
  // Eigene Regeln für Muster, die wir bei der Überarbeitung von Hand korrigiert haben.
  {
    files: ["**/*.{js,jsx,ts,tsx}"],
    plugins: { manduo },
    rules: {
      "manduo/hover-reveal-focus": "error",
      "manduo/new-tab-hint": "error",
      "manduo/toast-punctuation": "error",
      // Browser-Dialoge sind nicht gestaltbar, blockieren und sind schlecht zugänglich.
      "no-restricted-globals": [
        "error",
        {
          name: "prompt",
          message: "Eigenes Eingabefeld (Popover/Dialog) statt window.prompt.",
        },
        {
          name: "confirm",
          message: "AlertDialog bzw. ConfirmButton statt window.confirm.",
        },
        { name: "alert", message: "toast oder Alert statt window.alert." },
      ],
      "no-restricted-properties": [
        "error",
        {
          object: "window",
          property: "prompt",
          message: "Eigenes Eingabefeld (Popover/Dialog) statt window.prompt.",
        },
        {
          object: "window",
          property: "confirm",
          message: "AlertDialog bzw. ConfirmButton statt window.confirm.",
        },
        {
          object: "window",
          property: "alert",
          message: "toast oder Alert statt window.alert.",
        },
      ],
    },
  },
  // Override default ignores of eslint-config-next.
  globalIgnores([
    // Default ignores of eslint-config-next:
    ".next/**",
    "out/**",
    "build/**",
    "next-env.d.ts",
  ]),
])

export default eslintConfig
