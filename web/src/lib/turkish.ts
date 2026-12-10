// Turkish suffixes attach to the spoken form of a word, so interpolated names and numbers
// need theirs computed.

const BACK = 'aâıouû'
const FRONT = 'eiîöü'
const VOICELESS = 'çfhkpsştx'

/** Locative suffix ("Ayşe'de", "Mert'te"), or null when the name gives no reliable reading. */
export function trLocative(name: string): 'da' | 'de' | 'ta' | 'te' | null {
  const word = name.trim().toLocaleLowerCase('tr')
  const last = word.at(-1)
  if (!last || !/\p{L}/u.test(last)) return null
  const vowel = [...word].reverse().find((c) => BACK.includes(c) || FRONT.includes(c))
  if (!vowel) return null
  const consonant = VOICELESS.includes(last) ? 't' : 'd'
  return `${consonant}${BACK.includes(vowel) ? 'a' : 'e'}`
}

const ONES = ['', 'i', 'si', 'ü', 'ü', 'i', 'sı', 'si', 'i', 'u']
const TENS = ['', 'u', 'si', 'u', 'ı', 'si', 'ı', 'i', 'i', 'ı']

/** Possessive suffix of a count: "1'i", "2'si", "3'ü", "10'u". */
export function trPossessive(n: number): string {
  if (n === 0) return 'ı'
  if (n % 10) return ONES[n % 10] ?? 'i'
  if (n % 100) return TENS[(n % 100) / 10] ?? 'i'
  return n % 1000 ? 'ü' : 'i'
}
