import { defineConfig, globalIgnores } from "eslint/config"
import nextVitals from "eslint-config-next/core-web-vitals"
import nextTs from "eslint-config-next/typescript"
import jsxA11y from "eslint-plugin-jsx-a11y"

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
