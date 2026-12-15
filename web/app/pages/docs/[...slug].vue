<script setup lang="ts">
definePageMeta({ layout: 'docs' })

const { t } = useI18n()
const route = useRoute()

const { data: page } = await useAsyncData(`docs-${route.path}`, () =>
  queryCollection('docs').path(route.path).first(),
)
if (!page.value) {
  throw createError({ statusCode: 404, statusMessage: t('page.docs.notFound'), fatal: true })
}

const { data: surround } = await useAsyncData(`docs-surround-${route.path}`, () =>
  queryCollectionItemSurroundings('docs', route.path, { fields: ['description'] }),
)

useHead({ title: () => t('page.docs.headTitle', { title: page.value?.title ?? t('nav.docs') }) })
</script>

<template>
  <div v-if="page" class="flex gap-8">
    <article class="min-w-0 flex-1">
      <UPageHeader :title="page.title" :description="page.description" class="mb-6" />
      <ContentRenderer :value="page" />
      <USeparator class="my-8" />
      <UContentSurround :surround="surround ?? []" />
    </article>
    <aside v-if="page.body?.toc?.links?.length" class="hidden w-56 shrink-0 xl:block">
      <UContentToc :links="page.body.toc.links" :title="t('page.docs.toc')" class="sticky top-20" />
    </aside>
  </div>
</template>
