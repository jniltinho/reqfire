// The API client's pages: path, title, the permission that shows them, and the key of their icon.
export const clientRoutes = [
  { key: 'rest', to: '/client/rest', label: 'REST', perm: 'operate' },
  { key: 'graphql', to: '/client/graphql', label: 'GraphQL', perm: 'operate' },
  { key: 'realtime', to: '/client/realtime', label: 'Realtime', perm: 'operate' },
  { key: 'collections', to: '/client/collections', label: 'Collections', perm: 'read' },
  { key: 'environments', to: '/client/environments', label: 'Environments', perm: 'read' },
  { key: 'history', to: '/client/history', label: 'History', perm: 'self' },
]
