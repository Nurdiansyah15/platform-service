<script setup lang="ts">
// Shell beranda member (app hub): header (logo, mode warna, apps, menu akun) + konten di
// atas latar canvas + footer brand. Administrasi company lewat menu akun.
const brand = useBrand()
const year = new Date().getFullYear()
// Footer brand boleh sudah diawali "© <tahun>" (mis. dari env); buang agar tidak dobel.
const footer = computed(() => brand.footer?.replace(/^\s*©\s*\d{0,4}\s*/, '') ?? '')
</script>

<template>
  <div class="flex min-h-dvh flex-col bg-canvas">
    <header class="sticky top-0 z-40 border-b border-default bg-navbar/90 backdrop-blur">
      <div class="flex h-(--ui-header-height) items-center justify-between gap-3 px-4 sm:px-8">
        <BrandLogo to="/" size="sm" />
        <div class="flex items-center gap-2">
          <ColorModeButton />
          <AppsMenu />
          <UserMenu />
        </div>
      </div>
    </header>

    <main class="relative flex-1 overflow-hidden">
      <!-- Ornamen latar lembut (warna dari token tema). -->
      <div aria-hidden="true" class="pointer-events-none absolute inset-0 bg-[radial-gradient(60%_50%_at_50%_0%,var(--app-tile),transparent)] opacity-70" />
      <div class="relative mx-auto w-full max-w-7xl px-4 py-12 sm:px-8 sm:py-16">
        <slot />
      </div>
    </main>

    <footer class="py-6 text-center text-sm text-muted">
      © {{ year }} {{ footer }}
    </footer>
  </div>
</template>
