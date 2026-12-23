package main

import "fmt"

const pi = 3.1415926

func add(a int, b int) int {
 return a + b
}

func swap(a int, b int) (int,int) {
 return a,b
}

func main(){
  var name string = "Go"

  age := 18

  var x,y int = 10,20

  fmt.Println("语言",name)
  fmt.Println("年龄：", age)
  fmt.Println("x =", x, "y =", y)
  fmt.Println("圆周率：", pi)

  result := add(x,y)
  fmt.Println("add(x, y) =", result)

  a,b := swap(x,y)
  fmt.Println("swap 后：a =", a, "b =", b)
  fmt.Print("1 到 5：")
  for i :=1; i<=5; i++{
	fmt.Print(i, " ")
  }
  fmt.Println()

  nums :=[]int{1,2,3,4,5}
  sum:=0
  for _, n := range nums {
	sum += n
  }
  fmt.Println("切片求和：", sum)

  if age >= 18 {
	fmt.Println("已经成年")
  }else {
	fmt.Println("还未成年")
  }

  day := 3 
  switch day {
	case 1:
		fmt.Println("星期一")
	case 2:
		fmt.Println("星期二")
	case 3:
		fmt.Println("星期三")
	default:
		fmt.Println("其他日期")
  }


}
