"use client"

import { useFieldId } from "@/components/ui/field-scope"

import * as React from "react"
import { Select as SelectPrimitive } from "@base-ui/react/select"
import { cn } from "cn"
import { ChevronDownIcon, CheckIcon, ChevronUpIcon } from "lucide-react"
import { popupRow, popupRowHighlight, popupSurface } from "./popup-styles"

import { inputVariants } from "@/components/ui/input"

type SelectOption = { value: unknown; label: React.ReactNode }

const SelectLabelContext = React.createContext<
  ((value: unknown) => React.ReactNode) | null
>(null)

function declaredOptions(children: React.ReactNode): SelectOption[] {
  const options: SelectOption[] = []
  React.Children.forEach(children, (child) => {
    if (
      !React.isValidElement<{ value?: unknown; children?: React.ReactNode }>(
        child
      )
    )
      return
    if (child.type === SelectItem) {
      options.push({ value: child.props.value, label: child.props.children })
    } else if (
      child.type === SelectContent ||
      child.type === SelectGroup ||
      child.type === React.Fragment
    ) {
      options.push(...declaredOptions(child.props.children))
    }
  })
  return options
}

function Select<Value, Multiple extends boolean | undefined = false>({
  children,
  items,
  itemToStringLabel,
  isItemEqualToValue,
  ...props
}: SelectPrimitive.Root.Props<Value, Multiple>) {
  // Popup items are mounted lazily. Provide their labels before the first render.
  const options = items ?? declaredOptions(children)
  const entries: SelectOption[] = Array.isArray(options)
    ? options.flatMap((item: SelectOption | { items: SelectOption[] }) =>
        "items" in item ? item.items : [item]
      )
    : Object.entries(options).map(([value, label]) => ({
        value: value === "null" ? null : value,
        label,
      }))
  function labelFor(value: unknown): React.ReactNode {
    if (itemToStringLabel && value != null)
      return itemToStringLabel(value as Value)
    if (value && typeof value === "object" && "label" in value) {
      return value.label as React.ReactNode
    }
    const match = entries.find((item) =>
      isItemEqualToValue
        ? isItemEqualToValue(item.value as Value, value as Value)
        : Object.is(item.value, value)
    )
    return match?.label
  }

  return (
    <SelectPrimitive.Root
      {...props}
      items={options}
      itemToStringLabel={itemToStringLabel}
      isItemEqualToValue={isItemEqualToValue}
    >
      <SelectLabelContext value={labelFor}>{children}</SelectLabelContext>
    </SelectPrimitive.Root>
  )
}

function SelectGroup({ className, ...props }: SelectPrimitive.Group.Props) {
  return (
    <SelectPrimitive.Group
      data-slot="select-group"
      className={cn("scroll-my-1", className)}
      {...props}
    />
  )
}

function SelectValue({
  className,
  children,
  placeholder,
  ...props
}: SelectPrimitive.Value.Props) {
  const labelFor = React.useContext(SelectLabelContext)
  const content =
    children ??
    (labelFor &&
      ((value: unknown) => {
        function renderLabel(item: unknown) {
          return (
            labelFor?.(item) ??
            (item == null || item === ""
              ? (placeholder ?? "Bitte wählen")
              : "Auswahl nicht verfügbar")
          )
        }

        return Array.isArray(value)
          ? value.length
            ? value.map((item, index) => (
                <React.Fragment key={index}>
                  {index > 0 && ", "}
                  {renderLabel(item)}
                </React.Fragment>
              ))
            : renderLabel(null)
          : renderLabel(value)
      }))

  return (
    <SelectPrimitive.Value
      data-slot="select-value"
      className={cn("flex flex-1 text-left", className)}
      placeholder={placeholder}
      {...props}
    >
      {content}
    </SelectPrimitive.Value>
  )
}

function SelectTrigger({
  className,
  size = "default",
  children,
  ...props
}: SelectPrimitive.Trigger.Props & {
  size?: "sm" | "default"
}) {
  return (
    <SelectPrimitive.Trigger
      data-slot="select-trigger"
      data-size={size}
      className={cn(
        inputVariants({ size: size === "sm" ? "sm" : "base" }),
        "flex w-fit cursor-pointer items-center justify-between gap-1.5 whitespace-nowrap outline-none select-none disabled:cursor-not-allowed disabled:opacity-50 data-placeholder:text-muted-foreground *:data-[slot=select-value]:line-clamp-1 *:data-[slot=select-value]:flex *:data-[slot=select-value]:items-center *:data-[slot=select-value]:gap-1.5 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
        className
      )}
      {...props}
      id={useFieldId(props.id)}
    >
      {children}
      <SelectPrimitive.Icon
        render={
          <ChevronDownIcon className="pointer-events-none size-4 text-muted-foreground" />
        }
      />
    </SelectPrimitive.Trigger>
  )
}

function SelectContent({
  className,
  children,
  side = "bottom",
  sideOffset = 6,
  align = "center",
  alignOffset = 0,
  alignItemWithTrigger = false,
  ...props
}: SelectPrimitive.Popup.Props &
  Pick<
    SelectPrimitive.Positioner.Props,
    "align" | "alignOffset" | "side" | "sideOffset" | "alignItemWithTrigger"
  >) {
  return (
    <SelectPrimitive.Portal>
      <SelectPrimitive.Positioner
        side={side}
        sideOffset={sideOffset}
        align={align}
        alignOffset={alignOffset}
        alignItemWithTrigger={alignItemWithTrigger}
        className="isolate z-50"
      >
        <SelectPrimitive.Popup
          data-slot="select-content"
          data-align-trigger={alignItemWithTrigger}
          className={cn(
            popupSurface,
            "relative w-(--anchor-width) min-w-36 overflow-y-auto data-[align-trigger=true]:animate-none",
            className
          )}
          {...props}
        >
          <SelectScrollUpButton />
          <SelectPrimitive.List className="p-1">
            {children}
          </SelectPrimitive.List>
          <SelectScrollDownButton />
        </SelectPrimitive.Popup>
      </SelectPrimitive.Positioner>
    </SelectPrimitive.Portal>
  )
}

function SelectLabel({
  className,
  ...props
}: SelectPrimitive.GroupLabel.Props) {
  return (
    <SelectPrimitive.GroupLabel
      data-slot="select-label"
      className={cn("px-1.5 py-1 text-xs text-muted-foreground", className)}
      {...props}
    />
  )
}

function SelectItem({
  className,
  children,
  ...props
}: SelectPrimitive.Item.Props) {
  return (
    <SelectPrimitive.Item
      data-slot="select-item"
      className={cn(
        popupRow,
        popupRowHighlight,
        "pr-8 *:[span]:last:flex *:[span]:last:items-center *:[span]:last:gap-2",
        className
      )}
      {...props}
    >
      <SelectPrimitive.ItemText className="flex flex-1 shrink-0 gap-2 whitespace-nowrap">
        {children}
      </SelectPrimitive.ItemText>
      <SelectPrimitive.ItemIndicator
        render={
          <span className="pointer-events-none absolute right-2 flex size-4 items-center justify-center" />
        }
      >
        <CheckIcon className="pointer-events-none" />
      </SelectPrimitive.ItemIndicator>
    </SelectPrimitive.Item>
  )
}

function SelectSeparator({
  className,
  ...props
}: SelectPrimitive.Separator.Props) {
  return (
    <SelectPrimitive.Separator
      data-slot="select-separator"
      className={cn("pointer-events-none -mx-1 my-1 h-px bg-border", className)}
      {...props}
    />
  )
}

function SelectScrollUpButton({
  className,
  ...props
}: React.ComponentProps<typeof SelectPrimitive.ScrollUpArrow>) {
  return (
    <SelectPrimitive.ScrollUpArrow
      data-slot="select-scroll-up-button"
      className={cn(
        "top-0 z-10 flex w-full cursor-default items-center justify-center bg-popover py-1 [&_svg:not([class*='size-'])]:size-4",
        className
      )}
      {...props}
    >
      <ChevronUpIcon />
    </SelectPrimitive.ScrollUpArrow>
  )
}

function SelectScrollDownButton({
  className,
  ...props
}: React.ComponentProps<typeof SelectPrimitive.ScrollDownArrow>) {
  return (
    <SelectPrimitive.ScrollDownArrow
      data-slot="select-scroll-down-button"
      className={cn(
        "bottom-0 z-10 flex w-full cursor-default items-center justify-center bg-popover py-1 [&_svg:not([class*='size-'])]:size-4",
        className
      )}
      {...props}
    >
      <ChevronDownIcon />
    </SelectPrimitive.ScrollDownArrow>
  )
}

export {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectScrollDownButton,
  SelectScrollUpButton,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
}
