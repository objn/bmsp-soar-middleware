import { createRenderer } from 'vue'

export function harness() {
  const makeNode = (type, text = '') => ({ type, text, children: [], parent: null, props: {}, style: {}, addEventListener() {}, removeEventListener() {}, setAttribute() {}, removeAttribute() {}, focus() {}, querySelector(selector) { return find(this, node => node.type === selector) }, getRootNode() { return { activeElement: null } }, get options() { return this.children.filter(node => node.type === 'option') } })
  const root = makeNode('root')
  const find = (node, predicate) => predicate(node) ? node : node.children.map(child => find(child, predicate)).find(Boolean)
  const renderer = createRenderer({
    createElement: makeNode, createText: text => makeNode('text', text), createComment: text => makeNode('comment', text),
    setText: (node, text) => { node.text = text }, setElementText: (node, text) => { node.text = text; node.children = [] },
    parentNode: node => node.parent, nextSibling: node => node.parent?.children[node.parent.children.indexOf(node) + 1] || null,
    patchProp: (node, key, previous, value) => { node.props[key] = value; if (key === 'value') node.value = value },
    querySelector: selector => selector === 'body' ? root : find(root, node => `#${node.props.id}` === selector),
    insertStaticContent(content, parent, anchor) { const node = makeNode('static', content); const index = anchor ? parent.children.indexOf(anchor) : -1; parent.children.splice(index < 0 ? parent.children.length : index, 0, node); node.parent = parent; return [node, node] },
    insert(node, parent, anchor = null) { if (node.parent) node.parent.children.splice(node.parent.children.indexOf(node), 1); const index = anchor ? parent.children.indexOf(anchor) : -1; parent.children.splice(index < 0 ? parent.children.length : index, 0, node); node.parent = parent },
    remove(node) { node.parent?.children.splice(node.parent.children.indexOf(node), 1); node.parent = null },
  })
  return { root, find, renderer }
}
