import Image from "next/image"

import { cn } from "@/lib/utils"

export function ManduoLogo({ className }: { className?: string }) {
  return (
    <>
      <Image
        src="/manduo_black.png"
        alt="Manduo"
        width={3536}
        height={562}
        priority
        unoptimized
        className={cn("h-5 w-auto object-contain dark:hidden", className)}
      />
      <Image
        src="/manduo_white.png"
        alt="Manduo"
        width={3536}
        height={562}
        priority
        unoptimized
        className={cn("hidden h-5 w-auto object-contain dark:block", className)}
      />
    </>
  )
}

export function ManduoIcon({ className }: { className?: string }) {
  return (
    <>
      <Image
        src="/manduo_icon_black.png"
        alt="Manduo"
        width={707}
        height={448}
        priority
        unoptimized
        className={cn("h-4 w-auto object-contain dark:hidden", className)}
      />
      <Image
        src="/manduo_icon_white.png"
        alt="Manduo"
        width={707}
        height={448}
        priority
        unoptimized
        className={cn("hidden h-4 w-auto object-contain dark:block", className)}
      />
    </>
  )
}
