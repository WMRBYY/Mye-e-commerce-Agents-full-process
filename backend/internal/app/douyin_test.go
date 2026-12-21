package app

import (
	"context"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"os"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

func TestDouyinLive(t *testing.T) {
	path := os.Getenv("MEIYE_SANDBASE_TEST_DB")
	if path == "" || sandKey() == "" {
		t.Skip("explicit local test database and key required")
	}
	db, e := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.AutoMigrate(&model.DouyinSetting{}, &model.DouyinCall{}, &model.DouyinVideo{}, &model.DouyinPoint{}); e != nil {
		t.Fatal(e)
	}
	if e = db.FirstOrCreate(&model.DouyinSetting{ID: 1}).Error; e != nil {
		t.Fatal(e)
	}
	s := Service{repo: repository.New(db)}
	boards := []int{1001, 1002, 1003, 1004, 1005}
	if os.Getenv("MEIYE_COMMERCE_ONLY") == "1" {
		boards = []int{1006, 1007, 1008}
	}
	for _, board := range boards {
		var n int64
		db.Model(&model.DouyinVideo{}).Where("board=?", board).Count(&n)
		recheck := board == 1001 && os.Getenv("MEIYE_REPEAT_ONE") == "1"
		if n > 0 && !recheck {
			continue
		}
		pages := 1
		if recheck {
			pages = 2
		}
		if e = s.repo.SaveDouyinConfig(board, pages, false, 24); e != nil {
			t.Fatal(e)
		}
		db.Model(&model.DouyinSetting{}).Where("id=1").Update("lease", 0)
		if _, e = s.SyncDouyin(context.Background(), false); e != nil {
			t.Fatal(board, e)
		}
		rows, e := s.repo.DouyinBoard(board)
		if e != nil || len(rows) == 0 {
			t.Fatal(board, e)
		}
		var covers, urls, tags int
		seen := map[string]bool{}
		for _, v := range rows {
			if seen[v.ID] {
				t.Fatal("duplicate")
			}
			seen[v.ID] = true
			if v.Cover != "" {
				covers++
			}
			if v.VideoURL != "" {
				urls++
			}
			if v.Tag != "" {
				tags++
			}
		}
		t.Log(board, len(rows), covers, urls, tags)
	}
	stats, e := s.repo.DouyinStats()
	if e != nil {
		t.Fatal(e)
	}
	t.Log("attempts", stats.Calls, "successful", stats.Succeeded)
}
func TestDouyinCommerceFilter(t *testing.T) {
	raw := []byte(`{"outputs":[{"data":{"code":0,"data":{"page":{"page":1,"page_size":50},"objs":[{"item_id":"22","item_title":"猫咪"},{"item_id":"45","item_title":"洗衣液 #好物推荐"}]}}}]}`)
	rows, _, err := parseDouyin(raw, 1006, 1)
	if err != nil || len(rows) != 1 || rows[0].ID != "45" || rows[0].Board != 1006 || rows[0].Rank != 2 {
		t.Fatal(rows, err)
	}
	if _, _, err = parseDouyin(raw, 1007, 1); err == nil {
		t.Fatal("unrelated results accepted")
	}
}
func TestDouyinLibrary(t *testing.T) {
	s, db, _, _ := creationTestService(t)
	rows := []model.DouyinVideo{{ID: "1", Board: 1114, Industry: "玩具乐器", Title: "积木玩具"}, {ID: "1", Board: 1006, Title: "玩具"}, {ID: "2", Board: 1126, Title: "篮球鞋"}, {ID: "3", Board: 1114, Industry: "玩具乐器", Title: "吉他"}, {ID: "4", Board: 1002, Title: "50%"}}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		q, ids string
		n      int
	}{{"玩具", "", 1}, {"篮球", "", 1}, {"", "1114", 2}, {"%", "", 1}, {"篮球", "1114", 0}} {
		res, err := s.SearchDouyin(c.q, c.ids)
		if err != nil || res.(map[string]any)["total"] != c.n {
			t.Fatal(c, res, err)
		}
	}
	if _, err := s.SearchDouyin("", "999"); err == nil {
		t.Fatal("bad subject")
	}
	if sub, q, p := dySource(1114, 4); sub != 1001 || q != "玩具" || p != 2 {
		t.Fatal(sub, q, p)
	}
}
