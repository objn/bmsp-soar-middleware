import { parse, createScanner, SyntaxKind, printParseErrorCode } from 'jsonc-parser'

function read(source) {
  const errors = []
  const value = parse(source, errors, { disallowComments: false, allowTrailingComma: false })
  return { value, errors }
}
export function templateDiagnostics(source) {
  return read(source).errors.slice(0, 50).map(error => ({ from: error.offset, to: Math.min(source.length, error.offset + Math.max(1, error.length)), severity: 'error', message: printParseErrorCode(error.error) }))
}
export function parseTemplate(source) {
  const { value, errors } = read(source)
  if (errors.length) {
    const first = errors[0], before = source.slice(0, first.offset), line = before.split('\n').length, column = first.offset - before.lastIndexOf('\n')
    throw new SyntaxError(`${printParseErrorCode(first.error)} (line ${line}, column ${column})`)
  }
  return value
}
export function commentRanges(source) {
  const scanner = createScanner(source, false), ranges = []
  for (let kind = scanner.scan(); kind !== SyntaxKind.EOF; kind = scanner.scan()) {
    if (kind === SyntaxKind.LineCommentTrivia || kind === SyntaxKind.BlockCommentTrivia) ranges.push({ from: scanner.getTokenOffset(), to: scanner.getTokenOffset() + scanner.getTokenLength() })
  }
  return ranges
}
