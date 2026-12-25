def spaced_pair(left, right, gap):
    return compose.hbox(left, compose.hspace(gap), right)

def example():
    left = compose.empty_box(mm(20), mm(10))
    right = compose.empty_box(mm(30), mm(15))
    return spaced_pair(left, right, mm(5))
