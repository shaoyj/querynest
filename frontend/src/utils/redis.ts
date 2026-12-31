import type { RedisReply } from '@/types'

/** 常用 Redis 数据类型的中文/展示标签与配色分类。 */
export function redisTypeLabel(type?: string): string {
  switch (type) {
    case 'string':
      return 'String'
    case 'hash':
      return 'Hash'
    case 'list':
      return 'List'
    case 'set':
      return 'Set'
    case 'zset':
      return 'ZSet'
    case 'stream':
      return 'Stream'
    case 'none':
      return '不存在'
  }
  return type || '未知'
}

/** Redis 数据类型对应的单字母图标（键列表里紧凑展示）。 */
export function redisTypeShort(type?: string): string {
  switch (type) {
    case 'string':
      return 'S'
    case 'hash':
      return 'H'
    case 'list':
      return 'L'
    case 'set':
      return 'E'
    case 'zset':
      return 'Z'
    case 'stream':
      return 'X'
  }
  return '?'
}

export function redisTypeDesc(type?: string): string {
  switch (type) {
    case 'string':
      return '字符串'
    case 'hash':
      return '哈希表'
    case 'list':
      return '列表'
    case 'set':
      return '集合'
    case 'zset':
      return '有序集合'
    case 'stream':
      return '消息流'
  }
  return '键'
}

/** TTL（秒）的紧凑展示：-1 永久、-2 键不存在。 */
export function formatTTL(ttl: number): string {
  if (ttl === -1) return '永久'
  if (ttl === -2 || ttl === undefined || ttl === null) return '已失效'
  if (ttl <= 0) return '0s'
  const d = Math.floor(ttl / 86400)
  const h = Math.floor((ttl % 86400) / 3600)
  const m = Math.floor((ttl % 3600) / 60)
  const s = ttl % 60
  if (d > 0) return h > 0 ? `${d}天${h}小时` : `${d}天`
  if (h > 0) return m > 0 ? `${h}小时${m}分` : `${h}小时`
  if (m > 0) return s > 0 ? `${m}分${s}秒` : `${m}分`
  return `${s}秒`
}

export function formatTTLFull(ttl: number): string {
  if (ttl === -1) return '永不过期；执行 EXPIRE 可设置过期时间'
  if (ttl === -2) return '键不存在或已过期'
  return `剩余 ${ttl} 秒（${formatTTL(ttl)}）`
}

/** 把回复转为可复制的纯文本（贴近 redis-cli 输出）。 */
export function replyToText(r?: RedisReply, indent = 0): string {
  if (!r) return ''
  const pad = '  '.repeat(indent)
  switch (r.type) {
    case 'simple':
      return r.text || ''
    case 'error':
      return `(error) ${r.text || ''}`
    case 'integer':
      return `(integer) ${r.int ?? 0}`
    case 'bulk':
      return r.text || ''
    case 'nil':
      return '(nil)'
    case 'array': {
      const items = r.items || []
      if (!items.length) return '(empty array)'
      return items.map((it, i) => `${pad}${i + 1}) ${replyToText(it, indent + 1)}`).join('\n')
    }
  }
  return ''
}

const READ_ONLY_SAFE = new Set([
  'GET', 'MGET', 'STRLEN', 'GETRANGE', 'EXISTS', 'TYPE', 'TTL', 'PTTL', 'KEYS', 'SCAN', 'HSCAN', 'SSCAN', 'ZSCAN',
  'HGET', 'HMGET', 'HGETALL', 'HKEYS', 'HVALS', 'HLEN', 'HEXISTS', 'HSTRLEN', 'LLEN', 'LRANGE', 'LINDEX',
  'SMEMBERS', 'SISMEMBER', 'SCARD', 'SINTER', 'SUNION', 'SDIFF', 'ZCARD', 'ZSCORE', 'ZRANGE', 'ZREVRANGE',
  'ZRANK', 'ZCOUNT', 'XRANGE', 'XREVRANGE', 'XLEN', 'INFO', 'DBSIZE', 'PING', 'ECHO', 'TIME', 'LASTSAVE',
  'CONFIG', 'ACL', 'CLIENT', 'MEMORY', 'OBJECT', 'SLOWLOG', 'COMMAND', 'PUBSUB', 'RANDOMKEY', 'GEODIST', 'GEOPOS',
  'GEOSEARCH', 'PFCOUNT', 'SORT_RO', 'XINFO', 'XPENDING', 'DUMP', 'TOUCH', 'LCS', 'BITCOUNT', 'BITPOS',
])

/** 粗略判断命令是否会改写键空间：用于执行后通知键浏览器刷新与键详情。 */
export function isRedisWriteCommand(cmd?: string): boolean {
  if (!cmd) return false
  return !READ_ONLY_SAFE.has(cmd.toUpperCase())
}
