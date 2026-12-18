// Projektregeln für Manduo: Muster, die wir beim Durchgehen der Oberfläche
// (Dezember 2026) von Hand korrigiert haben, sollen nicht wiederkommen.

/** Alle statischen Textteile eines Ausdrucks (String, Template, Ternär, cn(...)). */
function stringParts(node) {
  if (!node) return []
  switch (node.type) {
    case "Literal":
      return typeof node.value === "string" ? [node.value] : []
    case "TemplateLiteral":
      return [node.quasis.map((q) => q.value.cooked ?? "").join(" ")]
    case "ConditionalExpression":
      return [...stringParts(node.consequent), ...stringParts(node.alternate)]
    case "LogicalExpression":
      return [...stringParts(node.left), ...stringParts(node.right)]
    case "CallExpression":
      return node.arguments.flatMap(stringParts)
    case "ArrayExpression":
      return node.elements.flatMap(stringParts)
    case "JSXExpressionContainer":
      return stringParts(node.expression)
    default:
      return []
  }
}

const hoverReveal = {
  meta: {
    type: "problem",
    docs: {
      description:
        "Nur beim Überfahren sichtbare Elemente müssen auch bei Tastaturfokus erscheinen (WCAG 2.1.1, 2.4.7).",
    },
    messages: {
      focus:
        "Element wird nur beim Überfahren sichtbar. Nutze <RowActions> (components/row-actions.tsx) oder ergänze focus-visible:opacity-100 oder focus-within:opacity-100 (und für Touch pointer-coarse:opacity-100).",
    },
    schema: [],
  },
  create(context) {
    return {
      JSXAttribute(node) {
        if (node.name.name !== "className" || !node.value) return
        const classes = stringParts(node.value).join(" ")
        if (!/(^|\s)opacity-0(\s|$)/.test(classes)) return
        if (!/group-hover(\/[\w-]+)?:opacity-100/.test(classes)) return
        if (
          /(focus-visible|focus-within|group-focus[\w/-]*|has-focus[\w-]*|data-highlighted|group-has-focus[\w/-]*):opacity-100/.test(
            classes
          )
        )
          return
        context.report({ node, messageId: "focus" })
      },
    }
  },
}

/** Das JSX-Element, dessen Inhalt für einen Link zählt (bei render={<a … />} der umgebende Knopf). */
function linkOwner(opening) {
  const element = opening.parent
  if (!opening.selfClosing) return element
  let node = element.parent
  while (node && node.type !== "JSXAttribute") {
    if (node.type === "JSXElement" || node.type === "Program") return element
    node = node.parent
  }
  return node ? node.parent.parent : element
}

function mentionsNewTab(node) {
  let found = false
  const visit = (n) => {
    if (!n || found || typeof n !== "object") return
    if (n.type === "JSXIdentifier" && /^NewTabHint$/.test(n.name)) found = true
    if (
      (n.type === "Literal" || n.type === "JSXText") &&
      typeof n.value === "string" &&
      /neue[nmr]? (Tab|Fenster)/i.test(n.value)
    )
      found = true
    for (const key of Object.keys(n)) {
      if (key === "parent") continue
      const value = n[key]
      if (Array.isArray(value)) value.forEach(visit)
      else if (value && typeof value.type === "string") visit(value)
    }
  }
  visit(node)
  return found
}

const newTabHint = {
  meta: {
    type: "problem",
    docs: {
      description:
        "Links in neuem Tab kündigen das auch Screenreadern an: <NewTabHint /> oder Text „neuer Tab“ (WCAG 3.2.5, 2.4.4). Ein Symbol allein reicht nicht.",
    },
    messages: {
      hint: "Link öffnet einen neuen Tab, ohne es anzukündigen. Ergänze <NewTabHint /> im Linktext.",
      rel: 'Link mit target="_blank" braucht rel="noreferrer" oder rel="noopener".',
    },
    schema: [],
  },
  create(context) {
    return {
      JSXOpeningElement(node) {
        const target = node.attributes.find(
          (a) => a.type === "JSXAttribute" && a.name.name === "target"
        )
        if (!target || target.value?.value !== "_blank") return
        const rel = node.attributes.find(
          (a) => a.type === "JSXAttribute" && a.name.name === "rel"
        )
        if (!rel) context.report({ node, messageId: "rel" })
        const owner = linkOwner(node)
        const wrapper =
          owner.parent?.type === "JSXElement" &&
          owner.parent.openingElement.name.name === "IconTip"
            ? owner.parent.openingElement
            : null
        if (!mentionsNewTab(owner) && !mentionsNewTab(wrapper))
          context.report({ node, messageId: "hint" })
      },
    }
  },
}

const toastPunctuation = {
  meta: {
    type: "suggestion",
    docs: {
      description:
        "Meldungen (toast) sind ganze Sätze und enden mit einem Satzzeichen.",
    },
    messages: {
      punctuation:
        "Meldung endet ohne Satzzeichen: „{{text}}“. Bitte mit Punkt abschließen.",
    },
    schema: [],
  },
  create(context) {
    const check = (n) => {
      if (!n) return
      if (n.type === "JSXExpressionContainer") return check(n.expression)
      if (n.type === "ConditionalExpression") {
        check(n.consequent)
        check(n.alternate)
        return
      }
      let text
      if (n.type === "Literal" && typeof n.value === "string") text = n.value
      else if (n.type === "TemplateLiteral") {
        const last = n.quasis[n.quasis.length - 1].value.cooked ?? ""
        if (last === "") return // endet mit einem Platzhalter, nicht prüfbar
        text = last
      } else return
      if (!/[.!?…]\s*$/.test(text))
        context.report({ node: n, messageId: "punctuation", data: { text } })
    }
    return {
      // Erfolgsmeldung von ActionForm und CreateDialog
      JSXAttribute(node) {
        if (node.name.name === "success") check(node.value)
      },
      CallExpression(node) {
        const callee = node.callee
        if (
          callee.type !== "MemberExpression" ||
          callee.object.type !== "Identifier" ||
          callee.object.name !== "toast" ||
          !["success", "error", "info", "warning", "message"].includes(
            callee.property.name
          )
        )
          return
        check(node.arguments[0])
      },
    }
  },
}

const plugin = {
  meta: { name: "manduo" },
  rules: {
    "hover-reveal-focus": hoverReveal,
    "new-tab-hint": newTabHint,
    "toast-punctuation": toastPunctuation,
  },
}

export default plugin
