package main

import "fmt"

// 定义结构体：描述一个学生
type Student struct {
	Name string
	Age  int
	Score int
}

// 定义方法：接收者是 Student
func (s Student) GetInfo() string {
	return fmt.Sprintf("姓名：%s，年龄：%d，成绩：%d", s.Name, s.Age, s.Score)
}

// 指针接收者方法：可以修改原结构体
func (s *Student) AddScore(delta int) {
	s.Score += delta
}

func main() {
	// 方式一：按字段名初始化
	stu1 := Student{
		Name:  "Alice",
		Age:   18,
		Score: 90,
	}

	// 方式二：按顺序初始化，不推荐，字段顺序要严格一致
	stu2 := Student{"Bob", 20, 85}

	fmt.Println(stu1.GetInfo())
	fmt.Println(stu2.GetInfo())

	// 访问字段
	fmt.Println("stu1 的名字：", stu1.Name)

	// 调用指针接收者方法，修改原对象
	stu1.AddScore(5)
	fmt.Println("加分后：", stu1.GetInfo())

	// 结构体指针
	p := &stu2
	fmt.Println("通过指针访问名字：", p.Name)

	// 匿名结构体
	config := struct {
		Host string
		Port int
	}{
		Host: "localhost",
		Port: 8080,
	}
	fmt.Println("配置：", config.Host, config.Port)
}

