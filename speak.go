package main

import "fmt"

// 定义接口：要求有 Speak 方法
type Speaker interface {
	Speak() string
}

// 定义结构体
type Dog struct {
	Name string
}

type Cat struct {
	Name string
}

// Dog 实现 Speaker 接口
func (d Dog) Speak() string {
	return d.Name + " 说：汪汪汪"
}

// Cat 实现 Speaker 接口
func (c Cat) Speak() string {
	return c.Name + " 说：喵喵喵"
}

// 接收 Speaker 接口类型，不关心具体是狗还是猫
func MakeSound(s Speaker) {
	fmt.Println(s.Speak())
}

func main() {
	dog := Dog{Name: "旺财"}
	cat := Cat{Name: "小花"}

	// 都可以传给 MakeSound
	MakeSound(dog)
	MakeSound(cat)

	// 接口变量可以保存不同实现
	var s Speaker
	s = dog
	fmt.Println(s.Speak())

	s = cat
	fmt.Println(s.Speak())

	// 类型断言：判断接口里实际存的是什么类型
	value, ok := s.(Cat)
	if ok {
		fmt.Println("当前是猫：", value.Name)
	} else {
		fmt.Println("当前不是猫")
	}

	// 空接口：可以接收任意类型
	var anyValue interface{}
	anyValue = 123
	fmt.Println("空接口值：", anyValue)

	// 空接口类型断言
	num, ok := anyValue.(int)
	if ok {
		fmt.Println("它是整数：", num)
	}
}

