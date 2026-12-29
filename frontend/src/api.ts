/** Wails 桥接层：实现原 window.api 契约，将界面调用转发到 Go 后端绑定。 */
import type { AppApi } from '../shared/application-interface'
import type { Item, ItemFilter, ItemInput } from '../shared/types'
import type { ImportDraft, SearchPage } from '../shared/bangumi'
import {
  AddItem,
  CheckForUpdates,
  DeleteItem,
  DeleteItems,
  GetPlatform,
  ImportCatalog,
  ListFonts,
  ListItems,
  ListTags,
  PickCover,
  SearchCatalog,
  SetTheme,
  UpdateItem
} from './wailsjs/go/main/App'
import { internal } from './wailsjs/go/models'

function toGoInput(input: ItemInput): internal.ItemInput {
  return internal.ItemInput.createFrom({
    ...input,
    tags: input.tags ?? []
  })
}

function toGoFilter(filter?: ItemFilter): internal.ItemFilter {
  return internal.ItemFilter.createFrom({
    category: filter?.category ?? '',
    status: filter?.status ?? '',
    keyword: filter?.keyword ?? '',
    tag: filter?.tag ?? ''
  })
}

export async function initAppApi(): Promise<void> {
  const platform = await GetPlatform()

  const api: AppApi = {
    platform,
    updates: {
      check: () => CheckForUpdates()
    },
    fonts: {
      list: async () => (await ListFonts()) ?? []
    },
    bangumi: {
      search: async (keyword, category, offset = 0) =>
        (await SearchCatalog(keyword, category ?? '', offset)) as unknown as SearchPage,
      import: async (source, id) =>
        (await ImportCatalog(source, String(id))) as unknown as ImportDraft
    },
    theme: {
      set: (theme, dimmed = false) => SetTheme(theme, dimmed)
    },
    items: {
      list: async (filter) => ((await ListItems(toGoFilter(filter))) ?? []) as unknown as Item[],
      add: async (input) => (await AddItem(toGoInput(input))) as unknown as Item,
      update: async (id, input) =>
        ((await UpdateItem(id, toGoInput(input))) ?? null) as unknown as Item | null,
      delete: (id) => DeleteItem(id),
      deleteMany: (ids) => DeleteItems(ids)
    },
    tags: {
      list: async () => (await ListTags()) ?? []
    },
    cover: {
      pick: async () => {
        const name = await PickCover()
        return name || null
      }
    }
  }

  window.api = api
}
