package main

import "fmt"

func main() {
	// 切片：长度可变的数组
	nums := []int{10, 20, 30}
	fmt.Println("初始切片：", nums)
	fmt.Println("长度：", len(nums), "容量：", cap(nums))

	// 追加元素
	nums = append(nums, 40, 50)
	fmt.Println("追加后：", nums)

	// 切片截取：左闭右开
	part := nums[1:3]
	fmt.Println("nums[1:3]：", part)

	// 遍历切片
	for i, v := range nums {
		fmt.Printf("下标 %d，值 %d\n", i, v)
	}

	// map：键值对
	scores := map[string]int{
		"Alice": 90,
		"Bob":   85,
	}

	// 新增或修改
	scores["Charlie"] = 95
	fmt.Println("成绩表：", scores)

	// 读取
	fmt.Println("Alice 的成绩：", scores["Alice"])

	// 判断 key 是否存在
	value, ok := scores["David"]
	if ok {
		fmt.Println("David 的成绩：", value)
	} else {
		fmt.Println("David 不存在，默认值：", value)
	}

	// 删除 key
	delete(scores, "Bob")
	fmt.Println("删除 Bob 后：", scores)

	// 遍历 map
	for name, score := range scores {
		fmt.Printf("%s 的成绩是 %d\n", name, score)
	}
}

