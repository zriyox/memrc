// Every string must exist in Chinese and English, with the same placeholders.
const load = async (lang) => Object.values(await import(`../app/frontend/src/text/${lang}.ts`))[0]
const [zh, en] = [await load('zh'), await load('en')]
const problems = []
const slots = (v) => JSON.stringify((JSON.stringify(v).match(/\{\w+\}/g) ?? []).sort())

for (const key of new Set([...Object.keys(zh), ...Object.keys(en)])) {
  if (!(key in zh)) problems.push(`${key}: missing in Chinese`)
  else if (!(key in en)) problems.push(`${key}: missing in English`)
  else if (slots(zh[key]) !== slots(en[key])) problems.push(`${key}: placeholders differ`)
  else if (key !== 'switchLang' && /[一-鿿]/.test(JSON.stringify(en[key]))) problems.push(`${key}: Chinese in the English text`)
  else if (JSON.stringify([zh[key], en[key]]).includes('—')) problems.push(`${key}: em dash`)
}

for (const p of problems) console.log(`✗ ${p}`)
process.exit(problems.length ? 1 : 0)
