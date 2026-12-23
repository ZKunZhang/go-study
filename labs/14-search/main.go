// 内存倒排索引，支持文档替换、删除和多个词的 AND 查询。
package main

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"unicode"
)

type Index struct {
	mu       sync.RWMutex
	docs     map[string][]string
	postings map[string]map[string]struct{}
}

func NewIndex() *Index {
	return &Index{docs: make(map[string][]string), postings: make(map[string]map[string]struct{})}
}

// 连续的 Unicode 字母或数字组成一个词，中文练习文本需用空格分词。
func tokenize(text string) []string {
	terms := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	seen := make(map[string]bool)
	unique := make([]string, 0, len(terms))
	for _, term := range terms {
		if !seen[term] {
			seen[term] = true
			unique = append(unique, term)
		}
	}
	return unique
}
func (idx *Index) remove(id string) {
	for _, term := range idx.docs[id] {
		delete(idx.postings[term], id)
		if len(idx.postings[term]) == 0 {
			delete(idx.postings, term)
		}
	}
	delete(idx.docs, id)
}
func (idx *Index) Add(id, text string) {
	terms := tokenize(text)
	idx.mu.Lock()
	defer idx.mu.Unlock()
	idx.remove(id)
	idx.docs[id] = terms
	for _, term := range terms {
		if idx.postings[term] == nil {
			idx.postings[term] = make(map[string]struct{})
		}
		idx.postings[term][id] = struct{}{}
	}
}
func (idx *Index) Delete(id string) { idx.mu.Lock(); defer idx.mu.Unlock(); idx.remove(id) }
func (idx *Index) Search(query string) []string {
	terms := tokenize(query)
	if len(terms) == 0 {
		return nil
	}
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	// 从最短倒排列表开始，减少交集计算量。
	sort.Slice(terms, func(i, j int) bool { return len(idx.postings[terms[i]]) < len(idx.postings[terms[j]]) })
	var out []string
	for id := range idx.postings[terms[0]] {
		match := true
		for _, term := range terms[1:] {
			if _, ok := idx.postings[term][id]; !ok {
				match = false
				break
			}
		}
		if match {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}
func main() {
	idx := NewIndex()
	idx.Add("1", "Go 并发 后端")
	idx.Add("2", "Go 网络 编程")
	fmt.Println("Go 查询", idx.Search("go"))
	fmt.Println("并发后端查询", idx.Search("并发 后端"))
}
