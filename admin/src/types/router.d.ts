import 'vue-router'

declare module 'vue-router' {
  interface RouteMeta {
    title?: string
    group?: string
    public?: boolean
  }
}

export {}
