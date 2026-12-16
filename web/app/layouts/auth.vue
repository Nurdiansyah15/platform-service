<template>
  <div class="relative flex min-h-dvh items-center justify-center bg-auth p-4">
    <div class="absolute top-4 right-4 flex items-center gap-2">
      <ColorModeButton />
      <LocaleSwitcher />
    </div>
    <div class="w-full max-w-md">
      <div class="mb-8 flex justify-center">
        <BrandLogo />
      </div>
      <slot />
    </div>
  </div>
</template>
